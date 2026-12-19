package doctor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type fakeSys struct {
	paths   map[string]string // tool -> path
	outputs map[string]string // "name args" -> output
	fails   map[string]bool
	env     map[string]string
	goos    string
}

func (f fakeSys) system() System {
	return System{
		LookPath: func(name string) (string, error) {
			if p, ok := f.paths[name]; ok {
				return p, nil
			}
			return "", exec.ErrNotFound
		},
		Run: func(ctx context.Context, dir, name string, args ...string) (string, error) {
			key := filepath.Base(name) + " " + strings.Join(args, " ")
			if key == "slow --version" {
				<-ctx.Done()
				return "", ctx.Err()
			}
			if f.fails[key] {
				return "", errors.New("exit status 1")
			}
			return f.outputs[key], nil
		},
		Getenv: func(k string) string { return f.env[k] },
		GOOS:   f.goos,
	}
}

func byID(checks []Check) map[string]Check {
	m := map[string]Check{}
	for _, c := range checks {
		if _, dup := m[c.ID]; !dup {
			m[c.ID] = c
		}
	}
	return m
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	bin := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module x\n\ngo 1.27\n")
	write(".nvmrc", "v20\n")
	write("package.json", `{"engines": {"node": ">=18 <21"}}`)
	write(".python-version", "3.11\n")
	write(".tool-versions", "golang 1.26.0 # pinned\nterraform 1.5.0\n")

	sep := string(os.PathListSeparator)
	missing := filepath.Join(bin, "nope")
	f := fakeSys{
		paths: map[string]string{"java": "/bin/java", "git": "/bin/git", "go": "/bin/go", "node": "/bin/node", "python3": "/bin/python3", "docker": "/bin/docker", "slow": "/bin/slow"},
		outputs: map[string]string{
			"git --version":               "git version 2.43.0",
			"go version":                  "go version go1.26.0 linux/amd64",
			"node --version":              "v20.11.1",
			"python3 --version":           "Python 3.12.1",
			"java -version":               "Picked up JAVA_TOOL_OPTIONS: -Dx=127.0.0.1\nopenjdk version \"21.0.1\" 2023-10-17\n",
			"docker --version":            "Docker version 24.0.7, build x",
			"git config --get user.name":  "Castle",
			"git config --get user.email": "",
		},
		fails: map[string]bool{"docker version --format {{.Server.Version}}": true},
		env:   map[string]string{"PATH": bin + sep + bin + sep + missing + sep, "GOTOOLCHAIN": "local"},
		goos:  runtime.GOOS,
	}
	checks := Run(context.Background(), f.system(), Options{Dir: dir, Require: []string{"docker", "make", "slow"}, Timeout: 50 * time.Millisecond})
	m := byID(checks)

	expect := map[string]string{
		"tool.git":         OK,
		"tool.go":          OK,
		"tool.node":        OK,
		"tool.npm":         Skip,
		"tool.python":      OK,
		"tool.make":        Fail, // required, missing
		"tool.slow":        Fail, // required, timed out
		"docker.daemon":    Fail, // required, unreachable
		"git.identity":     Warn,
		"path.missing":     Warn,
		"path.duplicate":   Warn,
		"path.empty_entry": Warn,
	}
	for id, want := range expect {
		if m[id].Status != want {
			t.Errorf("%s: got %q (%s), want %q", id, m[id].Status, m[id].Message, want)
		}
	}
	if m["tool.java"].Version != "21.0.1" {
		t.Errorf("java: %+v", m["tool.java"])
	}
	if m["tool.go"].Version != "1.26.0" || m["tool.slow"].Message == "" || !strings.Contains(m["tool.slow"].Message, "timed out") {
		t.Errorf("tool details: %+v %+v", m["tool.go"], m["tool.slow"])
	}
	if !strings.Contains(m["git.identity"].Message, "user.email") || strings.Contains(m["git.identity"].Message, "Castle") {
		t.Errorf("git identity message must name the key, not the value: %q", m["git.identity"].Message)
	}

	// Project checks, in file order.
	var project []Check
	for _, c := range checks {
		if c.Group == GroupProject {
			project = append(project, c)
		}
	}
	want := []struct{ status, contains string }{
		{Fail, "go.mod needs go 1.27, found 1.26.0"},
		{OK, ".nvmrc needs node v20"},
		{OK, "package.json needs node >=18 <21"},
		{Fail, ".python-version needs python 3.11, found 3.12.1"},
		{OK, ".tool-versions needs go 1.26.0"},
	}
	if len(project) != len(want) {
		t.Fatalf("project checks: %+v", project)
	}
	for i, w := range want {
		if project[i].Status != w.status || !strings.Contains(project[i].Message, w.contains) {
			t.Errorf("project %d: %+v, want %s %q", i, project[i], w.status, w.contains)
		}
	}

	// With automatic toolchain switching, an old go is only a warning.
	f.env["GOTOOLCHAIN"] = ""
	m = byID(Run(context.Background(), f.system(), Options{Dir: dir}))
	if m["project.go"].Status != Warn || !strings.Contains(m["project.go"].Message, "download") {
		t.Errorf("toolchain switch: %+v", m["project.go"])
	}

	s := Summarize(checks)
	if s.Fail == 0 || s.Warn == 0 || s.OK == 0 || s.Skip == 0 {
		t.Errorf("summary: %+v", s)
	}
}

func TestPathChecksWindowsCase(t *testing.T) {
	dir := t.TempDir()
	f := fakeSys{env: map[string]string{"PATH": dir + ";" + strings.ToUpper(dir) + `\`}, goos: "windows"}
	checks := pathChecks(f.system())
	if len(checks) != 1 || checks[0].ID != "path.duplicate" {
		t.Errorf("got %+v", checks)
	}
	f = fakeSys{env: map[string]string{}, goos: "linux"}
	if c := pathChecks(f.system()); c[0].Status != Fail {
		t.Errorf("empty PATH: %+v", c)
	}
}

func TestRealSystemFindsGo(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	m := byID(Run(context.Background(), RealSystem(), Options{Dir: t.TempDir(), Timeout: 30 * time.Second}))
	want := strings.TrimPrefix(runtime.Version(), "go")
	if c := m["tool.go"]; c.Status != OK || !strings.HasPrefix(want, c.Version) {
		t.Errorf("go: %+v, runtime %s", c, runtime.Version())
	}
}

func TestVersions(t *testing.T) {
	f := fakeSys{
		paths: map[string]string{"go": "/usr/bin/go", "node": "/usr/bin/node", "pip3": "/usr/bin/pip3", "mytool": "/opt/mytool", "broken": "/bin/broken"},
		outputs: map[string]string{
			"go version":       "go version go1.26.0 linux/amd64",
			"node --version":   "v22.3.0",
			"pip3 --version":   "pip 24.0 from /usr/lib/python3/dist-packages/pip (python 3.12)",
			"mytool --version": "mytool 0.9",
		},
		fails: map[string]bool{"broken --version": true},
	}
	all := Versions(context.Background(), f.system(), nil, ".", time.Second)
	if len(all) != len(VersionToolNames()) {
		t.Fatalf("got %d tools", len(all))
	}
	got := map[string]ToolVersion{}
	for _, v := range all {
		got[v.Name] = v
	}
	if got["go"].Version != "1.26.0" || got["node"].Version != "22.3.0" || got["pip"].Version != "24.0" || got["ruby"].Found {
		t.Errorf("versions: %+v", got)
	}
	named := Versions(context.Background(), f.system(), []string{"MyTool", "go", "broken", "absent"}, ".", time.Second)
	if named[0].Name != "mytool" || named[0].Version != "0.9" || named[1].Name != "go" || named[2].Error == "" || named[3].Found {
		t.Errorf("named: %+v", named)
	}
}
