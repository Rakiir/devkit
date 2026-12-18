// Package config loads the optional user configuration file and resolves the
// effective settings from flags, environment variables, the file and built-in
// defaults, in that order of precedence.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Output formats.
const (
	OutputHuman = "human"
	OutputJSON  = "json"
)

// Color modes.
const (
	ColorAuto   = "auto"
	ColorAlways = "always"
	ColorNever  = "never"
)

// Verbosity levels.
const (
	VerbosityQuiet   = "quiet"
	VerbosityNormal  = "normal"
	VerbosityVerbose = "verbose"
)

// Environment variables read by the configuration layer.
const (
	EnvConfig    = "DEVKIT_CONFIG"
	EnvOutput    = "DEVKIT_OUTPUT"
	EnvColor     = "DEVKIT_COLOR"
	EnvVerbosity = "DEVKIT_VERBOSITY"
	EnvNoColor   = "NO_COLOR"
)

// Sources of a resolved setting.
const (
	SourceFlag    = "flag"
	SourceEnv     = "env"
	SourceFile    = "file"
	SourceDefault = "default"
)

// File is the content of the YAML configuration file.
type File struct {
	Output    string `yaml:"output,omitempty"`
	Color     string `yaml:"color,omitempty"`
	Verbosity string `yaml:"verbosity,omitempty"`
	// Commands holds default flag values per command, keyed by the command
	// path without the program name, joined with dots (for example
	// "data.uuid"). Values are applied only to flags not given explicitly.
	Commands map[string]map[string]any `yaml:"commands,omitempty"`
}

// DefaultPath returns the configuration file location for the given OS:
// %APPDATA%\devkit\config.yaml on Windows, and
// $XDG_CONFIG_HOME/devkit/config.yaml (default ~/.config) elsewhere.
// DEVKIT_CONFIG overrides the location on every platform.
func DefaultPath(goos string, getenv func(string) string) (string, error) {
	if p := strings.TrimSpace(getenv(EnvConfig)); p != "" {
		return p, nil
	}
	if goos == "windows" {
		appData := getenv("APPDATA")
		if appData == "" {
			return "", errors.New("APPDATA is not set")
		}
		return filepath.Join(appData, "devkit", "config.yaml"), nil
	}
	// The XDG spec says relative values must be ignored. goos is not the
	// host OS in tests, so check for a Unix absolute path directly.
	if xdg := getenv("XDG_CONFIG_HOME"); strings.HasPrefix(xdg, "/") {
		return filepath.Join(xdg, "devkit", "config.yaml"), nil
	}
	home := getenv("HOME")
	if home == "" {
		return "", errors.New("HOME is not set")
	}
	return filepath.Join(home, ".config", "devkit", "config.yaml"), nil
}

// Load reads and parses the file at path. A missing file is not an error:
// Load returns an empty File and found == false.
func Load(path string) (f File, found bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return File{}, false, nil
	}
	if err != nil {
		return File{}, false, err
	}
	f, err = Parse(data)
	return f, true, err
}

// Parse parses YAML configuration. Unknown top-level keys are rejected so that
// typos are reported instead of silently ignored.
func Parse(data []byte) (File, error) {
	var f File
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return File{}, err
	}
	if err := f.validate(); err != nil {
		return File{}, err
	}
	return f, nil
}

func (f File) validate() error {
	if err := check("output", f.Output, OutputHuman, OutputJSON); err != nil {
		return err
	}
	if err := check("color", f.Color, ColorAuto, ColorAlways, ColorNever); err != nil {
		return err
	}
	return check("verbosity", f.Verbosity, VerbosityQuiet, VerbosityNormal, VerbosityVerbose)
}

// check reports whether value is empty or one of allowed.
func check(name, value string, allowed ...string) error {
	if value == "" {
		return nil
	}
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return fmt.Errorf("invalid %s %q (want one of: %s)", name, value, strings.Join(allowed, ", "))
}

// Overrides are the settings given explicitly on the command line. Empty
// fields were not given.
type Overrides struct {
	Output    string
	Color     string
	Verbosity string
}

// Settings are the effective global settings.
type Settings struct {
	Output    string            `json:"output"`
	Color     string            `json:"color"`
	Verbosity string            `json:"verbosity"`
	Sources   map[string]string `json:"sources"`
}

// Resolve merges flags, environment variables, the file and built-in
// defaults, highest precedence first.
func Resolve(flags Overrides, getenv func(string) string, file File) (Settings, error) {
	s := Settings{Sources: map[string]string{}}

	envColor := strings.TrimSpace(getenv(EnvColor))
	if envColor == "" && getenv(EnvNoColor) != "" {
		envColor = ColorNever
	}

	fields := []struct {
		name    string
		dst     *string
		flag    string
		env     string
		envName string
		file    string
		def     string
		allowed []string
	}{
		{"output", &s.Output, flags.Output, strings.TrimSpace(getenv(EnvOutput)), EnvOutput, file.Output, OutputHuman,
			[]string{OutputHuman, OutputJSON}},
		{"color", &s.Color, flags.Color, envColor, EnvColor, file.Color, ColorAuto,
			[]string{ColorAuto, ColorAlways, ColorNever}},
		{"verbosity", &s.Verbosity, flags.Verbosity, strings.TrimSpace(getenv(EnvVerbosity)), EnvVerbosity, file.Verbosity, VerbosityNormal,
			[]string{VerbosityQuiet, VerbosityNormal, VerbosityVerbose}},
	}
	for _, fd := range fields {
		switch {
		case fd.flag != "":
			*fd.dst, s.Sources[fd.name] = fd.flag, SourceFlag
		case fd.env != "":
			if err := check(fd.envName, fd.env, fd.allowed...); err != nil {
				return Settings{}, err
			}
			*fd.dst, s.Sources[fd.name] = fd.env, SourceEnv
		case fd.file != "":
			*fd.dst, s.Sources[fd.name] = fd.file, SourceFile
		default:
			*fd.dst, s.Sources[fd.name] = fd.def, SourceDefault
		}
	}
	return s, nil
}
