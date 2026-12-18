package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaultPath(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		env     map[string]string
		want    string
		wantErr bool
	}{
		{"linux home", "linux", map[string]string{"HOME": "/home/u"}, filepath.Join("/home/u", ".config", "devkit", "config.yaml"), false},
		{"darwin uses .config", "darwin", map[string]string{"HOME": "/Users/u"}, filepath.Join("/Users/u", ".config", "devkit", "config.yaml"), false},
		{"xdg", "linux", map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/xdg"}, filepath.Join("/xdg", "devkit", "config.yaml"), false},
		{"relative xdg ignored", "linux", map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "rel"}, filepath.Join("/home/u", ".config", "devkit", "config.yaml"), false},
		{"windows", "windows", map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`}, filepath.Join(`C:\Users\u\AppData\Roaming`, "devkit", "config.yaml"), false},
		{"override", "linux", map[string]string{"DEVKIT_CONFIG": "/tmp/x.yaml"}, "/tmp/x.yaml", false},
		{"no home", "linux", map[string]string{}, "", true},
		{"no appdata", "windows", map[string]string{}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DefaultPath(tt.goos, envMap(tt.env))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	f, found, err := Load(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil || found {
		t.Fatalf("found=%v err=%v, want not found and no error", found, err)
	}
	if f.Output != "" || f.Commands != nil {
		t.Errorf("expected empty file, got %+v", f)
	}
}

func TestLoadValidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := "output: json\ncolor: never\nverbosity: quiet\ncommands:\n  data.uuid:\n    count: 3\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	f, found, err := Load(path)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if f.Output != OutputJSON || f.Color != ColorNever || f.Verbosity != VerbosityQuiet {
		t.Errorf("unexpected values: %+v", f)
	}
	if f.Commands["data.uuid"]["count"] != 3 {
		t.Errorf("command defaults not parsed: %+v", f.Commands)
	}
}

func TestLoadPermissionError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file mode permissions are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("output: json\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path); err == nil {
		t.Fatal("expected a permission error")
	}
}

func TestParseErrors(t *testing.T) {
	tests := map[string]string{
		"unknown key":   "outptu: json\n",
		"bad output":    "output: xml\n",
		"bad color":     "color: sometimes\n",
		"bad verbosity": "verbosity: loud\n",
		"bad yaml":      "output: [\n",
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(data)); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestParseEmpty(t *testing.T) {
	if _, err := Parse(nil); err != nil {
		t.Fatalf("empty config should parse: %v", err)
	}
}

func TestResolvePrecedence(t *testing.T) {
	file := File{Output: OutputJSON, Color: ColorAlways, Verbosity: VerbosityQuiet}

	t.Run("defaults", func(t *testing.T) {
		s, err := Resolve(Overrides{}, envMap(nil), File{})
		if err != nil {
			t.Fatal(err)
		}
		if s.Output != OutputHuman || s.Color != ColorAuto || s.Verbosity != VerbosityNormal {
			t.Errorf("unexpected defaults: %+v", s)
		}
		if s.Sources["output"] != SourceDefault {
			t.Errorf("source = %q", s.Sources["output"])
		}
	})

	t.Run("file over defaults", func(t *testing.T) {
		s, _ := Resolve(Overrides{}, envMap(nil), file)
		if s.Output != OutputJSON || s.Sources["output"] != SourceFile {
			t.Errorf("got %+v", s)
		}
	})

	t.Run("env over file", func(t *testing.T) {
		env := envMap(map[string]string{EnvOutput: "human", EnvVerbosity: "verbose", EnvNoColor: "1"})
		s, err := Resolve(Overrides{}, env, file)
		if err != nil {
			t.Fatal(err)
		}
		if s.Output != OutputHuman || s.Verbosity != VerbosityVerbose || s.Color != ColorNever {
			t.Errorf("got %+v", s)
		}
		if s.Sources["color"] != SourceEnv {
			t.Errorf("color source = %q", s.Sources["color"])
		}
	})

	t.Run("DEVKIT_COLOR over NO_COLOR", func(t *testing.T) {
		env := envMap(map[string]string{EnvColor: "always", EnvNoColor: "1"})
		s, _ := Resolve(Overrides{}, env, File{})
		if s.Color != ColorAlways {
			t.Errorf("color = %q", s.Color)
		}
	})

	t.Run("flags over env", func(t *testing.T) {
		env := envMap(map[string]string{EnvOutput: "human"})
		s, _ := Resolve(Overrides{Output: OutputJSON, Color: ColorNever, Verbosity: VerbosityQuiet}, env, file)
		if s.Output != OutputJSON || s.Sources["output"] != SourceFlag {
			t.Errorf("got %+v", s)
		}
	})

	t.Run("invalid env", func(t *testing.T) {
		_, err := Resolve(Overrides{}, envMap(map[string]string{EnvOutput: "yaml"}), File{})
		if err == nil || !strings.Contains(err.Error(), EnvOutput) {
			t.Errorf("expected error naming %s, got %v", EnvOutput, err)
		}
	})
}
