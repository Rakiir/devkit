package deps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func list(m Manifest) string {
	var parts []string
	for _, d := range m.Dependencies {
		s := d.Name + "@" + d.Version + ":" + d.Kind
		if d.Group != "" {
			s += "/" + d.Group
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

func TestParse(t *testing.T) {
	tests := []struct {
		name, content, eco, want string
	}{
		{"go.mod", "module x\n\ngo 1.26\n\nrequire github.com/a/b v1.0.0\n\nrequire (\n\tgithub.com/c/d v0.2.0 // indirect\n\tgolang.org/x/sys v0.1.0\n)\n",
			"go", "github.com/a/b@v1.0.0:runtime golang.org/x/sys@v0.1.0:runtime github.com/c/d@v0.2.0:indirect"},
		{"package.json", `{"name":"x","dependencies":{"react":"^18.2.0"},"devDependencies":{"vitest":"^1.0.0"},"peerDependencies":{"vue":"3"}}`,
			"npm", "react@^18.2.0:runtime vue@3:peer vitest@^1.0.0:dev"},
		{"composer.json", `{"require":{"php":">=8.1","ext-json":"*","monolog/monolog":"^3.0"},"require-dev":{"phpunit/phpunit":"^10"}}`,
			"composer", "monolog/monolog@^3.0:runtime phpunit/phpunit@^10:dev"},
		{"requirements-dev.txt", "# tools\n-r requirements.txt\npytest>=8  # tests\nblack==24.1.0\n--index-url https://x\nrequests[socks] ; python_version < '3.13'\n",
			"pypi", "black@==24.1.0:dev pytest@>=8:dev requests@:dev"},
		{"pyproject.toml", "[project]\nname='x'\ndependencies=['httpx>=0.27', 'rich']\n[project.optional-dependencies]\ncli=['typer']\n[dependency-groups]\ndev=['pytest', {include-group='lint'}]\n",
			"pypi", "httpx@>=0.27:runtime rich@:runtime typer@:optional/cli pytest@:dev/dev"},
		{"pyproject.toml", "[tool.poetry.dependencies]\npython='^3.12'\nflask='^3.0'\n[tool.poetry.group.test.dependencies]\npytest={version='^8'}\n",
			"pypi", "flask@^3.0:runtime pytest@^8:dev/test"},
		{"Pipfile", "[packages]\ndjango='*'\n[dev-packages]\nmypy={version='>=1'}\n", "pypi", "django@*:runtime mypy@>=1:dev"},
		{"Cargo.toml", "[package]\nname='x'\n[dependencies]\nserde={version='1', features=['derive']}\nlocal={path='../local'}\n[dev-dependencies]\ninsta='1.39'\n[build-dependencies]\ncc='1'\n",
			"cargo", "local@path: ../local:runtime serde@1:runtime insta@1.39:dev cc@1:build"},
		{"Gemfile", "source 'https://rubygems.org'\ngem 'rails', '~> 7.1', '>= 7.1.2'\ngem \"pg\"\ngroup :development, :test do\n  gem 'rspec' # tests\n  [1].each do |x|\n  end\nend\ngem 'puma'\n",
			"rubygems", "pg@:runtime puma@:runtime rails@~> 7.1, >= 7.1.2:runtime rspec@:dev/development,test"},
		{"pom.xml", "<project><dependencies><dependency><groupId>org.a</groupId><artifactId>core</artifactId><version>1.2</version></dependency><dependency><groupId>junit</groupId><artifactId>junit</artifactId><version>4.13</version><scope>test</scope></dependency></dependencies><dependencyManagement><dependencies><dependency><groupId>x</groupId><artifactId>managed</artifactId></dependency></dependencies></dependencyManagement></project>",
			"maven", "org.a:core@1.2:runtime junit:junit@4.13:dev"},
		{"app.csproj", `<Project Sdk="Microsoft.NET.Sdk"><ItemGroup><PackageReference Include="Newtonsoft.Json" Version="13.0.3" /><PackageReference Include="StyleCop.Analyzers" Version="1.1" PrivateAssets="all" /><PackageReference Include="Serilog"><Version>3.1</Version></PackageReference></ItemGroup></Project>`,
			"nuget", "Newtonsoft.Json@13.0.3:runtime Serilog@3.1:runtime StyleCop.Analyzers@1.1:build"},
	}
	for _, tt := range tests {
		dir := t.TempDir()
		m, err := Parse(write(t, dir, tt.name, tt.content))
		if err != nil || m.Error != "" {
			t.Errorf("%s: %v %s", tt.name, err, m.Error)
			continue
		}
		if m.Ecosystem != tt.eco || list(m) != tt.want {
			t.Errorf("%s:\n got %s %s\nwant %s %s", tt.name, m.Ecosystem, list(m), tt.eco, tt.want)
		}
	}
}

func TestParseLockfileAndErrors(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "package.json", `{"dependencies":{"a":"1"}}`)
	write(t, dir, "yarn.lock", "")
	m, err := Parse(p)
	if err != nil || m.Lockfile != "yarn.lock" {
		t.Errorf("lockfile: %+v %v", m, err)
	}
	m, err = Parse(write(t, dir, "Cargo.toml", "[dependencies\n"))
	if err != nil || m.Error == "" || len(m.Dependencies) != 0 {
		t.Errorf("broken TOML: %+v %v", m, err)
	}
	m, _ = Parse(write(t, dir, "composer.json", `{"require":["x"]}`))
	if m.Error == "" {
		t.Error("bad composer.json: no error")
	}
	if _, err := Parse(filepath.Join(dir, "go.mod")); err == nil {
		t.Error("missing file: no error")
	}
	for name, want := range map[string]bool{
		"requirements.txt": true, "requirements-dev.txt": true, "dev-requirements.txt": true, "requirements/base.txt": false,
		"x.csproj": true, "package.json": true, "notes.txt": false, "package-lock.json": false,
	} {
		if IsManifest(name) != want {
			t.Errorf("IsManifest(%s) = %v", name, !want)
		}
	}
	if c := Counts([]Manifest{m, {Dependencies: []Dependency{{Kind: KindDev}, {Kind: KindDev}}}}); c[KindDev] != 2 {
		t.Errorf("counts: %v", c)
	}
}
