package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/docker"
	"github.com/Rakiir/devkit/internal/docker/dockertest"
	"github.com/Rakiir/devkit/internal/tui/picker"
)

const fakePS = `{"ID":"aaa111","Names":"app-web-1","Image":"nginx","State":"running","Status":"Up 2 hours","CreatedAt":"2026-12-01 10:00:00 +0000 UTC"}
{"ID":"bbb222","Names":"app-db-1","Image":"postgres","State":"running","Status":"Up 2 hours","CreatedAt":"2026-12-01 10:00:00 +0000 UTC"}
`

// dockerHarness returns a harness whose docker client is the fake.
func dockerHarness(t *testing.T, f *dockertest.Fake) *harness {
	h := newHarness(t)
	h.now = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	h.setup = func(a *app) { a.newDocker = func() (*docker.Client, error) { return f.Client(), nil } }
	return h
}

func interactive(h *harness, pick pickFunc) {
	prev := h.setup
	yes := true
	h.setup = func(a *app) {
		prev(a)
		a.interactive = &yes
		a.pick = pick
	}
}

func TestDockerUnavailable(t *testing.T) {
	h := newHarness(t)
	h.setup = func(a *app) { a.newDocker = func() (*docker.Client, error) { return nil, docker.ErrNoDocker } }
	if r := h.run("docker", "disk"); r.code != clierr.ExitEnvironment {
		t.Errorf("no docker: %d %q", r.code, r.stderr)
	}
	f := dockertest.New()
	f.Stderr["version --format {{.Server.Version}}"] = "Cannot connect to the Docker daemon at unix:///var/run/docker.sock"
	r := dockerHarness(t, f).run("docker", "stats", "--json")
	if r.code != clierr.ExitEnvironment || !strings.Contains(r.stderr, "is Docker running") {
		t.Errorf("daemon down: %d %q", r.code, r.stderr)
	}
}

func TestDockerDiskAndStats(t *testing.T) {
	f := dockertest.New()
	f.Out["system df --format {{json .}}"] = `{"Type":"Images","TotalCount":"3","Active":"1","Size":"1GB","Reclaimable":"600MB (60%)"}` + "\n"
	f.Out["container stats --no-stream --no-trunc --format {{json .}}"] = `{"ID":"a","Name":"web","CPUPerc":"1.00%","MemUsage":"10MiB / 1GiB","MemPerc":"1%","NetIO":"1kB / 2kB","BlockIO":"0B / 0B","PIDs":"3"}
{"ID":"b","Name":"db","CPUPerc":"5.00%","MemUsage":"200MiB / 1GiB","MemPerc":"20%","NetIO":"1kB / 2kB","BlockIO":"0B / 0B","PIDs":"9"}
`
	h := dockerHarness(t, f)
	r := h.run("docker", "disk")
	if r.code != 0 || !strings.Contains(r.stdout, "Images") || !strings.Contains(r.stderr, "docker cleanup") {
		t.Errorf("disk: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if m := decodeJSON(t, h.run("docker", "disk", "--json").stdout); m["reclaimable"] != float64(600e6) {
		t.Errorf("disk json: %v", m)
	}
	r = h.run("docker", "stats")
	if r.code != 0 || strings.Index(r.stdout, "db") > strings.Index(r.stdout, "web") {
		t.Errorf("stats sorted by cpu: %q", r.stdout)
	}
	r = h.run("docker", "stats", "--sort", "name")
	if strings.Index(r.stdout, "db") > strings.Index(r.stdout, "web") {
		t.Errorf("stats by name: %q", r.stdout)
	}
	if r := h.run("docker", "stats", "--sort", "size"); r.code != clierr.ExitUsage {
		t.Errorf("bad sort: %d", r.code)
	}
}

func TestDockerCleanup(t *testing.T) {
	f := dockertest.New()
	f.Out["container ls --no-trunc --format {{json .}} --all"] = `{"ID":"old1","Names":"old","Image":"alpine","State":"exited","Status":"Exited (0)","CreatedAt":"2026-12-10 10:00:00 +0000 UTC"}` + "\n"
	f.Out["image ls --no-trunc --format {{json .}} --filter dangling=true"] = `{"ID":"sha256:dead","Repository":"<none>","Tag":"<none>","Size":"50MB","CreatedAt":"2026-12-01 10:00:00 +0000 UTC"}` + "\n"
	f.Out["network ls --no-trunc --filter dangling=true --format {{json .}}"] = ""
	f.Out["system df --format {{json .}}"] = ""
	f.Fallback = func(args []string) (string, bool) { return "", strings.HasSuffix(args[1], "rm") }
	h := dockerHarness(t, f)

	r := h.run("docker", "cleanup")
	if r.code != 0 || !strings.Contains(r.stdout, "old") || !strings.Contains(r.stderr, "Nothing was removed") || f.Called("container rm") {
		t.Errorf("preview: %d %q %q", r.code, r.stdout, r.stderr)
	}
	h.writeConfig("commands:\n  docker.cleanup:\n    yes: true\n")
	if r := h.run("docker", "cleanup"); f.Called("container rm") || !strings.Contains(r.stderr, "only be given on the command line") {
		t.Errorf("config --yes removed things: %q", r.stderr)
	}
	m := decodeJSON(t, h.run("docker", "cleanup", "-y", "--json").stdout)
	if m["removed"] != float64(2) || m["dry_run"] != false || !f.Called("container rm old1") || !f.Called("image rm sha256:dead") {
		t.Errorf("remove: %v %v", m, f.Calls)
	}

	for _, args := range [][]string{
		{"docker", "cleanup", "--only", "pods"},
		{"docker", "cleanup", "--older-than", "soon"},
		{"docker", "cleanup", "-i"}, // not a terminal
	} {
		if r := h.run(args...); r.code != clierr.ExitUsage {
			t.Errorf("%v: %d %q", args, r.code, r.stderr)
		}
	}

	// Interactive: choose only the image.
	f.Calls = nil
	interactive(h, func(_ context.Context, items []picker.Item, opts picker.Options) ([]int, error) {
		if !opts.Multi || len(opts.Selected) != 2 {
			t.Errorf("picker options: %+v", opts)
		}
		return []int{1}, nil
	})
	r = h.run("docker", "cleanup", "-i")
	if r.code != 0 || f.Called("container rm") || !f.Called("image rm sha256:dead") {
		t.Errorf("interactive: %d %q %v", r.code, r.stderr, f.Calls)
	}
	interactive(h, func(context.Context, []picker.Item, picker.Options) ([]int, error) { return nil, picker.ErrCanceled })
	if r := h.run("docker", "cleanup", "-i"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "canceled") {
		t.Errorf("canceled: %d %q", r.code, r.stderr)
	}
}

func TestParseAge(t *testing.T) {
	for in, want := range map[string]time.Duration{"": 0, "36h": 36 * time.Hour, "7d": 7 * 24 * time.Hour, "1.5d": 36 * time.Hour} {
		if got, err := parseAge(in); err != nil || got != want {
			t.Errorf("parseAge(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"x", "-1h", "-2d", "d"} {
		if _, err := parseAge(in); err == nil {
			t.Errorf("parseAge(%q): no error", in)
		}
	}
}

func TestDockerShell(t *testing.T) {
	f := dockertest.New()
	f.Out["container ls --no-trunc --format {{json .}}"] = fakePS
	h := dockerHarness(t, f)

	r := h.run("docker", "shell", "web")
	if r.code != 0 || !f.Called("container exec --interactive aaa111 sh -c") {
		t.Errorf("shell: %d %q %v", r.code, r.stderr, f.Calls)
	}
	f.AttachStdout = "PATH=/bin\n"
	r = h.run("docker", "shell", "db", "--user", "postgres", "--", "env")
	if r.code != 0 || r.stdout != "PATH=/bin\n" || !f.Called("container exec --interactive --user postgres bbb222 env") {
		t.Errorf("command: %d %q %v", r.code, r.stdout, f.Calls)
	}
	f.AttachCode = 3
	if r := h.run("docker", "shell", "db", "--", "false"); r.code != clierr.ExitGeneral {
		t.Errorf("failing command: %d", r.code)
	}
	if r := h.run("docker", "shell", "db"); r.code != 0 {
		t.Errorf("shell exit code is not an error: %d", r.code)
	}
	f.AttachCode = 127
	if r := h.run("docker", "shell", "db"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "has no shell") {
		t.Errorf("no shell: %d %q", r.code, r.stderr)
	}
	f.AttachCode = 0

	// No container named: not interactive, so a usage error listing them.
	if r := h.run("docker", "shell"); r.code != clierr.ExitUsage || !strings.Contains(r.stderr, "app-db-1, app-web-1") {
		t.Errorf("no name: %d %q", r.code, r.stderr)
	}
	if r := h.run("docker", "shell", "app"); r.code != clierr.ExitUsage || !strings.Contains(r.stderr, "matches 2 containers") {
		t.Errorf("ambiguous: %d %q", r.code, r.stderr)
	}
	if r := h.run("docker", "shell", "cache"); r.code != clierr.ExitUsage {
		t.Errorf("not found: %d", r.code)
	}
	if r := h.run("docker", "shell", "a", "b"); r.code != clierr.ExitUsage {
		t.Errorf("two names: %d", r.code)
	}

	// Interactive: the picker chooses.
	f.Calls = nil
	interactive(h, func(_ context.Context, items []picker.Item, _ picker.Options) ([]int, error) {
		if len(items) != 2 || items[0].Label != "app-db-1" {
			t.Errorf("items: %+v", items)
		}
		return []int{1}, nil
	})
	if r := h.run("docker", "shell", "app"); r.code != 0 || !f.Called("container exec --interactive aaa111") {
		t.Errorf("picked: %d %q %v", r.code, r.stderr, f.Calls)
	}
	interactive(h, func(context.Context, []picker.Item, picker.Options) ([]int, error) { return nil, errors.New("boom") })
	if r := h.run("docker", "shell"); r.code != clierr.ExitGeneral {
		t.Errorf("picker error: %d", r.code)
	}
}

func TestDockerLogs(t *testing.T) {
	f := dockertest.New()
	f.Out["container ls --no-trunc --format {{json .}} --all"] = fakePS
	f.AttachStdout = "starting\nERROR: disk full\nready"
	f.AttachStderr = "warning: slow\nerror: retry\n"
	h := dockerHarness(t, f)

	r := h.run("docker", "logs", "web", "-f", "--tail", "5", "--since", "10m", "-t")
	if r.code != 0 || !strings.Contains(r.stdout, "ready") || !f.Called("container logs --tail 5 --follow --timestamps --since 10m aaa111") {
		t.Errorf("logs: %d %q %v", r.code, r.stdout, f.Calls)
	}
	r = h.run("docker", "logs", "web", "--grep", "error", "-i")
	if r.stdout != "ERROR: disk full\n" || !strings.Contains(r.stderr, "error: retry") || strings.Contains(r.stderr, "slow") {
		t.Errorf("grep: %q %q", r.stdout, r.stderr)
	}
	r = h.run("docker", "logs", "web", "--json", "--grep", "ready|retry")
	if !strings.Contains(r.stdout, `{"stream":"stdout","line":"ready"}`) || !strings.Contains(r.stdout, `{"stream":"stderr","line":"error: retry"}`) {
		t.Errorf("json: %q", r.stdout)
	}
	for _, args := range [][]string{
		{"docker", "logs", "web", "--grep", "("},
		{"docker", "logs", "web", "--tail", "lots"},
	} {
		if r := h.run(args...); r.code != clierr.ExitUsage {
			t.Errorf("%v: %d", args, r.code)
		}
	}
	f.AttachCode = 1
	if r := h.run("docker", "logs", "db"); r.code != clierr.ExitGeneral {
		t.Errorf("docker failure: %d", r.code)
	}
}
