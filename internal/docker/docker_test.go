package docker_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/Rakiir/devkit/internal/docker"
	"github.com/Rakiir/devkit/internal/docker/dockertest"
)

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{
		"0B": 0, "13.1MB": 13100000, "620KiB": 634880, "15.71GiB": 16868484055, "1.2GB (35%)": 1200000000,
		"N/A": 0, "": 0, "12.29kB (75%)": 12290, "126B": 126,
	} {
		got, err := docker.ParseSize(in)
		if err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	if _, err := docker.ParseSize("12apples"); err == nil {
		t.Error("bad size: no error")
	}
	if docker.ParsePercent("12.5%") != 12.5 {
		t.Error("ParsePercent")
	}
}

func TestResolve(t *testing.T) {
	list := []docker.Container{
		{ID: "aaa111", Name: "app-web-1"}, {ID: "bbb222", Name: "app-db-1"}, {ID: "ccc333", Name: "web"}, {ID: "abc999", Name: "app-worker-1"},
	}
	for q, want := range map[string]string{"web": "web", "db": "app-db-1", "bbb": "app-db-1", "app-worker-1": "app-worker-1"} {
		if c, err := docker.Resolve(list, q); err != nil || c.Name != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", q, c.Name, err, want)
		}
	}
	var amb *docker.AmbiguousError
	if _, err := docker.Resolve(list, "app"); !errors.As(err, &amb) || len(amb.Matches) != 3 {
		t.Errorf("ambiguous: %v", err)
	}
	var nf *docker.NotFoundError
	if _, err := docker.Resolve(list, "nope"); !errors.As(err, &nf) {
		t.Errorf("not found: %v", err)
	}
}

func TestClient(t *testing.T) {
	f := dockertest.New()
	f.Out["system df --format {{json .}}"] = `{"Active":"1","Reclaimable":"11.84kB (0%)","Size":"13.11MB","TotalCount":"2","Type":"Images"}` + "\n"
	f.Out["container stats --no-stream --no-trunc --format {{json .}}"] = `{"BlockIO":"0B / 0B","CPUPerc":"1.50%","ID":"db23","MemPerc":"0.01%","MemUsage":"620KiB / 15.71GiB","Name":"web","NetIO":"168B / 126B","PIDs":"1"}` + "\n"
	f.Out["container ls --no-trunc --format {{json .}} --all"] = `{"ID":"b","Names":"zeta","Image":"alpine","State":"exited","Status":"Exited (0)","CreatedAt":"2026-12-19 14:12:06 +0000 UTC"}
{"ID":"a","Names":"alpha","Image":"alpine","State":"running","Status":"Up","CreatedAt":"bad"}
`
	c := f.Client()
	ctx := context.Background()
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	d, err := c.Disk(ctx)
	if err != nil || len(d) != 1 || d[0].Size != 13110000 || d[0].Total != 2 || d[0].Reclaimable != 11840 {
		t.Errorf("disk: %+v %v", d, err)
	}
	s, err := c.Stats(ctx, nil)
	if err != nil || len(s) != 1 || s[0].CPUPercent != 1.5 || s[0].MemUsage != 634880 || s[0].NetTx != 126 || s[0].PIDs != 1 {
		t.Errorf("stats: %+v %v", s, err)
	}
	cs, err := c.Containers(ctx, true)
	if err != nil || len(cs) != 2 || cs[0].Name != "alpha" || cs[1].Created.IsZero() || !cs[0].Created.IsZero() {
		t.Errorf("containers: %+v %v", cs, err)
	}

	f.Stderr["version --format {{.Server.Version}}"] = "Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?"
	var de *docker.DaemonError
	if err := c.Ping(ctx); !errors.As(err, &de) {
		t.Errorf("daemon down: %v", err)
	}
	f.Stderr["system df --format {{json .}}"] = "Error response from daemon: boom\nmore"
	if _, err := c.Disk(ctx); err == nil || err.Error() != "docker system df: boom" {
		t.Errorf("error text: %v", err)
	}
	f.Out["container stats --no-stream --no-trunc --format {{json .}} x"] = "not json\n"
	if _, err := c.Stats(ctx, []string{"x"}); err == nil {
		t.Error("bad JSON: no error")
	}
}

func TestNewWithoutDocker(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := docker.New(); !errors.Is(err, docker.ErrNoDocker) {
		t.Errorf("err = %v", err)
	}
}

// TestDaemon runs against a real Docker daemon when DEVKIT_DOCKER_TESTS=1.
func TestDaemon(t *testing.T) {
	if os.Getenv("DEVKIT_DOCKER_TESTS") != "1" {
		t.Skip("set DEVKIT_DOCKER_TESTS=1 to test against a Docker daemon")
	}
	c, err := docker.New()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Disk(ctx); err != nil {
		t.Error(err)
	}
	if _, err := c.Containers(ctx, true); err != nil {
		t.Error(err)
	}
	if _, err := c.Stats(ctx, nil); err != nil {
		t.Error(err)
	}
}
