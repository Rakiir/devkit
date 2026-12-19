package cleanup

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Rakiir/devkit/internal/docker"
	"github.com/Rakiir/devkit/internal/docker/dockertest"
)

var now = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

const (
	psAll    = "container ls --no-trunc --format {{json .}} --all"
	dangling = "image ls --no-trunc --format {{json .}} --filter dangling=true"
	allImg   = "image ls --no-trunc --format {{json .}}"
	nets     = "network ls --no-trunc --filter dangling=true --format {{json .}}"
	vols     = "volume ls --filter dangling=true --format {{json .}}"
	df       = "system df --format {{json .}}"
)

func fake() *dockertest.Fake {
	f := dockertest.New()
	f.Out[psAll] = `{"ID":"run1","Names":"web","Image":"nginx","State":"running","Status":"Up 2 days","CreatedAt":"2026-12-01 10:00:00 +0000 UTC"}
{"ID":"old1","Names":"old","Image":"alpine","State":"exited","Status":"Exited (0) 3 days ago","CreatedAt":"2026-12-10 10:00:00 +0000 UTC"}
{"ID":"new1","Names":"new","Image":"busybox","State":"created","Status":"Created","CreatedAt":"2026-12-19 11:00:00 +0000 UTC"}
`
	f.Out[dangling] = `{"ID":"sha256:dead00000000000000","Repository":"<none>","Tag":"<none>","Size":"50MB","CreatedAt":"2026-12-01 10:00:00 +0000 UTC"}` + "\n"
	f.Out[allImg] = f.Out[dangling] +
		`{"ID":"sha256:nginx0000000000000","Repository":"nginx","Tag":"latest","Size":"190MB","CreatedAt":"2026-11-01 10:00:00 +0000 UTC"}
{"ID":"sha256:alpine000000000000","Repository":"alpine","Tag":"3.20","Size":"8MB","CreatedAt":"2026-11-01 10:00:00 +0000 UTC"}
{"ID":"sha256:busybox00000000000","Repository":"busybox","Tag":"latest","Size":"4MB","CreatedAt":"2026-11-01 10:00:00 +0000 UTC"}
`
	f.Out["container ls --all --quiet --no-trunc"] = "run1\nold1\nnew1\n"
	f.Out["container inspect --format {{.Image}} run1"] = "sha256:nginx0000000000000\n"
	f.Out["container inspect --format {{.Image}} run1 new1"] = "sha256:nginx0000000000000\nsha256:busybox00000000000\n"
	f.Out[nets] = `{"ID":"net1","Name":"unused","CreatedAt":"2026-12-10 10:00:00.123 +0000 UTC"}` + "\n"
	f.Out[vols] = `{"Name":"` + strings.Repeat("a", 64) + `","Labels":""}
{"Name":"pgdata","Labels":""}
{"Name":"anon2","Labels":"com.docker.volume.anonymous="}
`
	f.Out[df] = `{"Type":"Build Cache","TotalCount":"5","Active":"0","Size":"2GB","Reclaimable":"1.5GB"}` + "\n"
	return f
}

func names(p Plan) string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it.Kind+":"+it.Name)
	}
	return strings.Join(out, " ")
}

func TestFindDefaults(t *testing.T) {
	p, err := Find(context.Background(), fake().Client(), Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	want := "containers:new containers:old images:<none> networks:unused build-cache:build cache"
	if got := names(p); got != want {
		t.Errorf("plan:\n got %s\nwant %s", got, want)
	}
	if p.Items[2].Size != 50e6 || p.Items[4].Size != 1.5e9 || p.Items[1].ID != "old1" {
		t.Errorf("items: %+v", p.Items)
	}
}

func TestFindOptions(t *testing.T) {
	f := fake()
	p, err := Find(context.Background(), f.Client(), Options{Now: now, AllImages: true, Volumes: true, OlderThan: 48 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	// "new" is too recent, so it and its busybox image stay; alpine is
	// freed by removing "old"; nginx is used by a running container.
	want := "containers:old images:<none> images:alpine:3.20 networks:unused volumes:(anonymous) volumes:(anonymous) build-cache:build cache"
	if got := names(p); got != want || p.NamedVolumes != 1 {
		t.Errorf("plan:\n got %s (named %d)\nwant %s", got, p.NamedVolumes, want)
	}
	if !strings.Contains(p.Items[len(p.Items)-1].Note, "older than") {
		t.Errorf("build cache note: %q", p.Items[len(p.Items)-1].Note)
	}

	p, err = Find(context.Background(), f.Client(), Options{Now: now, Only: []string{KindNetworks}, Volumes: true})
	if err != nil || names(p) != "networks:unused" {
		t.Errorf("--only networks: %s %v", names(p), err)
	}
	if err := ValidateKinds([]string{"pods"}); err == nil {
		t.Error("bad kind: no error")
	}
}

func TestRemove(t *testing.T) {
	f := fake()
	c := f.Client()
	opts := Options{Now: now, AllImages: true, Volumes: true}
	p, err := Find(context.Background(), c, opts)
	if err != nil {
		t.Fatal(err)
	}
	f.Fallback = func(args []string) (string, bool) {
		if args[0] == "builder" {
			return "ID  RECLAIMABLE\nx   true\nTotal:\t1.2GB\n", true
		}
		return "", strings.HasSuffix(args[1], "rm")
	}
	f.Stderr["image rm alpine:3.20"] = "Error response from daemon: conflict: unable to remove repository reference"
	var failed []string
	for i := range p.Items {
		if err := Remove(context.Background(), c, &p.Items[i], opts); err != nil {
			failed = append(failed, err.Error())
		}
	}
	for _, call := range []string{"container rm --volumes old1", "image rm sha256:dead00000000000000", "network rm net1", "volume rm anon2", "builder prune --force"} {
		if !f.Called(call) {
			t.Errorf("missing call %q in %v", call, f.Calls)
		}
	}
	if f.Called("container rm --force") || f.Called("image rm --force") || f.Called("volume rm pgdata") {
		t.Errorf("forced or named removal: %v", f.Calls)
	}
	if len(failed) != 1 || !strings.Contains(failed[0], "conflict") {
		t.Errorf("failures: %v", failed)
	}
	if bc := p.Items[len(p.Items)-1]; bc.Size != 1.2e9 {
		t.Errorf("build cache freed: %d", bc.Size)
	}
	Sort(p.Items)
}

// TestDaemon exercises Find and Remove against a real daemon when
// DEVKIT_DOCKER_TESTS=1. It creates and removes a stopped container.
func TestDaemon(t *testing.T) {
	if os.Getenv("DEVKIT_DOCKER_TESTS") != "1" {
		t.Skip("set DEVKIT_DOCKER_TESTS=1 to test against a Docker daemon")
	}
	c, err := docker.New()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := c.Run(ctx, "container", "create", "--name", "devkit-cleanup-test", "alpine", "true"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.Run(ctx, "container", "rm", "--force", "devkit-cleanup-test") })
	p, err := Find(ctx, c, Options{Only: []string{KindContainers}, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	for i := range p.Items {
		if p.Items[i].Name == "devkit-cleanup-test" {
			if err := Remove(ctx, c, &p.Items[i], Options{}); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Errorf("test container not planned: %s", names(p))
}
