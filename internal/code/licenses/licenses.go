// Package licenses finds the license of a project and of its installed
// dependencies, from license files and package metadata on disk. Nothing
// is downloaded and no package manager is run.
package licenses

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/Rakiir/devkit/internal/code/deps"
)

// Package is a dependency and its license.
type Package struct {
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	Ecosystem string `json:"ecosystem"`
	License   string `json:"license"`
	Source    string `json:"source,omitempty"` // file the license was read from
	// NotInstalled is set for a declared module or crate that is not on
	// disk, whose license is therefore unknown.
	NotInstalled bool `json:"not_installed,omitempty"`
}

// Project is the license of the project itself.
type Project struct {
	License string `json:"license"`
	Source  string `json:"source"`
}

// Result is the outcome of Scan.
type Result struct {
	Project  []Project
	Packages []Package
	// Missing lists ecosystems whose dependencies are declared but not
	// installed where Scan looks, so their licenses are not known.
	Missing []string
}

// Options control Scan.
type Options struct {
	GoModCache string // module cache; Go dependencies are skipped when empty
	CargoHome  string // Cargo home; Rust dependencies are skipped when empty
}

// licenseFile matches the usual names of license files.
func licenseFile(name string) bool {
	n := strings.ToUpper(name)
	for _, p := range []string{"LICENSE", "LICENCE", "COPYING", "UNLICENSE"} {
		if n == p || strings.HasPrefix(n, p+".") || strings.HasPrefix(n, p+"-") || strings.HasPrefix(n, p+"_") {
			return true
		}
	}
	return false
}

// maxLicenseFile is the most read of one license file.
const maxLicenseFile = 256 << 10

// FromDir identifies the license files directly inside dir.
func FromDir(dir string) []Project {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Project
	for _, e := range entries {
		if e.IsDir() || !licenseFile(e.Name()) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		data, err := readLimited(p)
		if err != nil {
			continue
		}
		out = append(out, Project{License: Identify(string(data)), Source: p})
	}
	return out
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, maxLicenseFile)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return nil, err
	}
	return buf[:n], nil
}

// licenseOf returns the license from the first license file in dir.
func licenseOf(dir string) (string, string) {
	for _, p := range FromDir(dir) {
		return p.License, p.Source
	}
	return Unknown, ""
}

// Scan reads the license of the project in dir and of its dependencies:
// npm packages in node_modules, Composer packages in vendor, Python
// packages in a .venv or venv folder, Go modules in the module cache (or
// vendor) and Rust crates in the Cargo registry.
func Scan(ctx context.Context, dir string, opts Options) (Result, error) {
	fi, err := os.Stat(dir)
	if err != nil {
		return Result{}, err
	}
	if !fi.IsDir() {
		return Result{}, &os.PathError{Op: "scan", Path: dir, Err: errors.New("not a directory")}
	}
	res := Result{Project: FromDir(dir)}
	res.Project = append(res.Project, manifestLicenses(dir)...)

	type scanner struct {
		eco      string
		declared string // manifest that declares dependencies of this ecosystem
		scan     func() ([]Package, bool)
	}
	scanners := []scanner{
		{"npm", "package.json", func() ([]Package, bool) { return npmPackages(ctx, filepath.Join(dir, "node_modules")) }},
		{"composer", "composer.json", func() ([]Package, bool) {
			return composerPackages(filepath.Join(dir, "vendor", "composer", "installed.json"))
		}},
		{"pypi", "", func() ([]Package, bool) { return pythonPackages(dir) }},
		{"go", "go.mod", func() ([]Package, bool) { return goModules(dir, opts.GoModCache) }},
		{"cargo", "Cargo.toml", func() ([]Package, bool) { return cargoCrates(dir, opts.CargoHome) }},
	}
	for _, s := range scanners {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		pkgs, found := s.scan()
		res.Packages = append(res.Packages, pkgs...)
		if !found && s.declared != "" && exists(filepath.Join(dir, s.declared)) && hasDeps(filepath.Join(dir, s.declared)) {
			res.Missing = append(res.Missing, s.eco)
		}
	}
	sort.SliceStable(res.Packages, func(i, j int) bool {
		a, b := res.Packages[i], res.Packages[j]
		if a.Ecosystem != b.Ecosystem {
			return a.Ecosystem < b.Ecosystem
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return res, nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func hasDeps(manifest string) bool {
	m, err := deps.Parse(manifest)
	return err == nil && len(m.Dependencies) > 0
}

// --- the project's own manifests ---

func manifestLicenses(dir string) []Project {
	var out []Project
	add := func(lic, src string) {
		if lic = strings.TrimSpace(lic); lic != "" {
			out = append(out, Project{License: Normalize(lic), Source: src})
		}
	}
	if p := filepath.Join(dir, "package.json"); exists(p) {
		if data, err := os.ReadFile(p); err == nil {
			add(npmLicense(data), p)
		}
	}
	if p := filepath.Join(dir, "composer.json"); exists(p) {
		var c struct {
			License any `json:"license"`
		}
		if data, err := os.ReadFile(p); err == nil && json.Unmarshal(data, &c) == nil {
			add(joinLicenses(c.License), p)
		}
	}
	if p := filepath.Join(dir, "Cargo.toml"); exists(p) {
		var c struct {
			Package struct {
				License string `toml:"license"`
			} `toml:"package"`
		}
		if _, err := toml.DecodeFile(p, &c); err == nil {
			add(c.Package.License, p)
		}
	}
	if p := filepath.Join(dir, "pyproject.toml"); exists(p) {
		var c struct {
			Project struct {
				License any `toml:"license"`
			} `toml:"project"`
			Tool struct {
				Poetry struct {
					License string `toml:"license"`
				} `toml:"poetry"`
			} `toml:"tool"`
		}
		if _, err := toml.DecodeFile(p, &c); err == nil {
			switch l := c.Project.License.(type) {
			case string:
				add(l, p)
			case map[string]any:
				if t, ok := l["text"].(string); ok && len(t) < 100 {
					add(t, p)
				}
			}
			add(c.Tool.Poetry.License, p)
		}
	}
	return out
}

// joinLicenses reads a license field that may be a string, a list of
// strings or objects with a "type", as package.json and composer.json allow.
func joinLicenses(v any) string {
	switch l := v.(type) {
	case string:
		return l
	case map[string]any:
		if t, ok := l["type"].(string); ok {
			return t
		}
	case []any:
		var parts []string
		for _, item := range l {
			if s := joinLicenses(item); s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) > 1 {
			return "(" + strings.Join(parts, " OR ") + ")"
		}
		if len(parts) == 1 {
			return parts[0]
		}
	}
	return ""
}

// --- npm ---

func npmLicense(data []byte) string {
	var p struct {
		License  any `json:"license"`
		Licenses any `json:"licenses"`
	}
	if json.Unmarshal(data, &p) != nil {
		return ""
	}
	if s := joinLicenses(p.License); s != "" {
		return s
	}
	return joinLicenses(p.Licenses)
}

func npmPackages(ctx context.Context, nm string) ([]Package, bool) {
	if !exists(nm) {
		return nil, false
	}
	var out []Package
	var visit func(dir string, depth int)
	visit = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil || ctx.Err() != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || !e.IsDir() && e.Type()&fs.ModeSymlink == 0 {
				continue
			}
			p := filepath.Join(dir, name)
			if strings.HasPrefix(name, "@") && depth == 0 {
				visit(p, 1)
				continue
			}
			data, err := os.ReadFile(filepath.Join(p, "package.json"))
			if err != nil {
				continue
			}
			var meta struct {
				Name    string `json:"name"`
				Version string `json:"version"`
				Private bool   `json:"private"`
			}
			if json.Unmarshal(data, &meta) != nil || meta.Name == "" {
				continue
			}
			pkg := Package{Name: meta.Name, Version: meta.Version, Ecosystem: "npm", License: Normalize(npmLicense(data)), Source: filepath.Join(p, "package.json")}
			if pkg.License == Unknown {
				if lic, src := licenseOf(p); lic != Unknown {
					pkg.License, pkg.Source = lic, src
				}
			}
			out = append(out, pkg)
		}
	}
	visit(nm, 0)
	return out, true
}

// --- Composer ---

func composerPackages(installed string) ([]Package, bool) {
	data, err := os.ReadFile(installed)
	if err != nil {
		return nil, false
	}
	type pkg struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		License any    `json:"license"`
	}
	var list []pkg
	var v2 struct {
		Packages []pkg `json:"packages"`
	}
	if json.Unmarshal(data, &v2) == nil && v2.Packages != nil {
		list = v2.Packages
	} else if json.Unmarshal(data, &list) != nil {
		return nil, true
	}
	var out []Package
	for _, p := range list {
		out = append(out, Package{Name: p.Name, Version: strings.TrimPrefix(p.Version, "v"), Ecosystem: "composer", License: Normalize(joinLicenses(p.License)), Source: installed})
	}
	return out, true
}

// --- Python ---

func pythonPackages(dir string) ([]Package, bool) {
	var sites []string
	for _, venv := range []string{".venv", "venv", "env"} {
		root := filepath.Join(dir, venv)
		if !exists(filepath.Join(root, "pyvenv.cfg")) {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(root, "lib", "python*", "site-packages"))
		sites = append(sites, matches...)
		if p := filepath.Join(root, "Lib", "site-packages"); exists(p) {
			sites = append(sites, p)
		}
	}
	if len(sites) == 0 {
		return nil, false
	}
	var out []Package
	for _, site := range sites {
		infos, _ := filepath.Glob(filepath.Join(site, "*.dist-info"))
		for _, info := range infos {
			meta := filepath.Join(info, "METADATA")
			pkg, ok := readPythonMetadata(meta)
			if !ok {
				continue
			}
			if pkg.License == Unknown {
				if lic, src := licenseOf(info); lic != Unknown {
					pkg.License, pkg.Source = lic, src
				} else if lic, src := licenseOf(filepath.Join(info, "licenses")); lic != Unknown {
					pkg.License, pkg.Source = lic, src
				}
			}
			out = append(out, pkg)
		}
	}
	return out, true
}

func readPythonMetadata(path string) (Package, bool) {
	data, err := readLimited(path)
	if err != nil {
		return Package{}, false
	}
	pkg := Package{Ecosystem: "pypi", Source: path}
	var expr, short string
	var classifiers []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			break // the headers end at the first blank line
		}
		k, v, ok := strings.Cut(line, ": ")
		if !ok {
			continue
		}
		switch k {
		case "Name":
			pkg.Name = v
		case "Version":
			pkg.Version = v
		case "License-Expression":
			expr = v
		case "License":
			short = v
		case "Classifier":
			if l, ok := strings.CutPrefix(v, "License :: "); ok {
				parts := strings.Split(l, " :: ")
				classifiers = append(classifiers, parts[len(parts)-1])
			}
		}
	}
	if pkg.Name == "" {
		return Package{}, false
	}
	switch {
	case expr != "":
		pkg.License = expr
	case short != "" && len(short) < 60 && !strings.Contains(short, "\n"):
		pkg.License = Normalize(short)
	case len(classifiers) > 0:
		for i, c := range classifiers {
			classifiers[i] = Normalize(c)
		}
		pkg.License = strings.Join(classifiers, " OR ")
	case short != "":
		pkg.License = Identify(short)
	default:
		pkg.License = Unknown
	}
	return pkg, true
}

// --- Go ---

// escapeModule applies the module cache's case encoding: "!" before each
// upper-case letter, which is then lowered.
func escapeModule(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func goModules(dir, cache string) ([]Package, bool) {
	gomod := filepath.Join(dir, "go.mod")
	m, err := deps.Parse(gomod)
	if err != nil || len(m.Dependencies) == 0 {
		return nil, false
	}
	vendor := filepath.Join(dir, "vendor")
	if !exists(filepath.Join(vendor, "modules.txt")) {
		vendor = ""
	}
	if cache == "" && vendor == "" {
		return nil, false
	}
	var out []Package
	found := false
	for _, d := range m.Dependencies {
		pkg := Package{Name: d.Name, Version: d.Version, Ecosystem: "go", License: Unknown, NotInstalled: true}
		var candidates []string
		if vendor != "" {
			candidates = append(candidates, filepath.Join(vendor, filepath.FromSlash(d.Name)))
		}
		if cache != "" {
			candidates = append(candidates, filepath.Join(cache, filepath.FromSlash(escapeModule(d.Name))+"@"+escapeModule(d.Version)))
		}
		for _, c := range candidates {
			if !exists(c) {
				continue
			}
			found, pkg.NotInstalled = true, false
			if lic, src := licenseOf(c); lic != Unknown {
				pkg.License, pkg.Source = lic, src
			}
			break
		}
		out = append(out, pkg)
	}
	if !found {
		return nil, false
	}
	return out, true
}

// --- Rust ---

func cargoCrates(dir, cargoHome string) ([]Package, bool) {
	lock := filepath.Join(dir, "Cargo.lock")
	if cargoHome == "" || !exists(lock) {
		return nil, false
	}
	var l struct {
		Package []struct {
			Name    string `toml:"name"`
			Version string `toml:"version"`
			Source  string `toml:"source"`
		} `toml:"package"`
	}
	if _, err := toml.DecodeFile(lock, &l); err != nil {
		return nil, false
	}
	registries, _ := filepath.Glob(filepath.Join(cargoHome, "registry", "src", "*"))
	if len(registries) == 0 {
		return nil, false
	}
	var out []Package
	found := false
	for _, p := range l.Package {
		if !strings.HasPrefix(p.Source, "registry+") {
			continue // the workspace's own crates, git and path dependencies
		}
		pkg := Package{Name: p.Name, Version: p.Version, Ecosystem: "cargo", License: Unknown, NotInstalled: true}
		for _, reg := range registries {
			crate := filepath.Join(reg, p.Name+"-"+p.Version)
			manifest := filepath.Join(crate, "Cargo.toml")
			if !exists(manifest) {
				continue
			}
			found, pkg.NotInstalled = true, false
			var c struct {
				Package struct {
					License string `toml:"license"`
				} `toml:"package"`
			}
			if _, err := toml.DecodeFile(manifest, &c); err == nil && c.Package.License != "" {
				pkg.License, pkg.Source = strings.ReplaceAll(c.Package.License, "/", " OR "), manifest
			} else if lic, src := licenseOf(crate); lic != Unknown {
				pkg.License, pkg.Source = lic, src
			}
			break
		}
		out = append(out, pkg)
	}
	if !found {
		return nil, false
	}
	return out, true
}
