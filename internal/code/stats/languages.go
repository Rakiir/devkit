package stats

import (
	"path/filepath"
	"strings"
)

// Language describes how to recognize a language and its comments.
type Language struct {
	Name   string
	Exts   []string    // lower-case extensions with the dot
	Names  []string    // exact file names
	Line   []string    // line comment markers
	Blocks [][2]string // block comment start and end markers
}

var (
	cLine   = []string{"//"}
	cBlock  = [][2]string{{"/*", "*/"}}
	hash    = []string{"#"}
	xmlBlck = [][2]string{{"<!--", "-->"}}
)

// Languages are the languages code stats recognizes.
var Languages = []Language{
	{Name: "Go", Exts: []string{".go"}, Line: cLine, Blocks: cBlock},
	{Name: "C", Exts: []string{".c", ".h"}, Line: cLine, Blocks: cBlock},
	{Name: "C++", Exts: []string{".cc", ".cpp", ".cxx", ".hh", ".hpp", ".hxx", ".ino"}, Line: cLine, Blocks: cBlock},
	{Name: "C#", Exts: []string{".cs"}, Line: cLine, Blocks: cBlock},
	{Name: "Objective-C", Exts: []string{".m", ".mm"}, Line: cLine, Blocks: cBlock},
	{Name: "Java", Exts: []string{".java"}, Line: cLine, Blocks: cBlock},
	{Name: "Kotlin", Exts: []string{".kt", ".kts"}, Line: cLine, Blocks: cBlock},
	{Name: "Scala", Exts: []string{".scala", ".sc"}, Line: cLine, Blocks: cBlock},
	{Name: "Groovy", Exts: []string{".groovy", ".gradle"}, Names: []string{"Jenkinsfile"}, Line: cLine, Blocks: cBlock},
	{Name: "JavaScript", Exts: []string{".js", ".mjs", ".cjs", ".jsx"}, Line: cLine, Blocks: cBlock},
	{Name: "TypeScript", Exts: []string{".ts", ".mts", ".cts", ".tsx"}, Line: cLine, Blocks: cBlock},
	{Name: "Rust", Exts: []string{".rs"}, Line: cLine, Blocks: cBlock},
	{Name: "Swift", Exts: []string{".swift"}, Line: cLine, Blocks: cBlock},
	{Name: "Dart", Exts: []string{".dart"}, Line: cLine, Blocks: cBlock},
	{Name: "Zig", Exts: []string{".zig"}, Line: cLine},
	{Name: "PHP", Exts: []string{".php"}, Line: []string{"//", "#"}, Blocks: cBlock},
	{Name: "Protocol Buffers", Exts: []string{".proto"}, Line: cLine, Blocks: cBlock},
	{Name: "CSS", Exts: []string{".css"}, Blocks: cBlock},
	{Name: "SCSS", Exts: []string{".scss", ".sass", ".less"}, Line: cLine, Blocks: cBlock},
	{Name: "Python", Exts: []string{".py", ".pyi", ".pyw"}, Line: hash},
	{Name: "Ruby", Exts: []string{".rb", ".rake", ".gemspec"}, Names: []string{"Gemfile", "Rakefile", "Vagrantfile"}, Line: hash, Blocks: [][2]string{{"=begin", "=end"}}},
	{Name: "Perl", Exts: []string{".pl", ".pm"}, Line: hash},
	{Name: "R", Exts: []string{".r"}, Line: hash},
	{Name: "Elixir", Exts: []string{".ex", ".exs"}, Line: hash},
	{Name: "Shell", Exts: []string{".sh", ".bash", ".zsh", ".fish", ".ksh"}, Line: hash},
	{Name: "PowerShell", Exts: []string{".ps1", ".psm1", ".psd1"}, Line: hash, Blocks: [][2]string{{"<#", "#>"}}},
	{Name: "Batch", Exts: []string{".bat", ".cmd"}, Line: []string{"REM ", "rem ", "@REM ", "@rem ", "::"}},
	{Name: "Makefile", Exts: []string{".mk", ".mak"}, Names: []string{"Makefile", "makefile", "GNUmakefile"}, Line: hash},
	{Name: "CMake", Exts: []string{".cmake"}, Names: []string{"CMakeLists.txt"}, Line: hash},
	{Name: "Dockerfile", Exts: []string{".dockerfile"}, Names: []string{"Dockerfile", "Containerfile"}, Line: hash},
	{Name: "Terraform", Exts: []string{".tf", ".tfvars", ".hcl"}, Line: []string{"#", "//"}, Blocks: cBlock},
	{Name: "Nix", Exts: []string{".nix"}, Line: hash, Blocks: cBlock},
	{Name: "YAML", Exts: []string{".yaml", ".yml"}, Line: hash},
	{Name: "TOML", Exts: []string{".toml"}, Line: hash},
	{Name: "INI", Exts: []string{".ini", ".cfg", ".conf"}, Line: []string{"#", ";"}},
	{Name: "JSON", Exts: []string{".json", ".jsonc", ".json5"}, Line: cLine, Blocks: cBlock},
	{Name: "SQL", Exts: []string{".sql"}, Line: []string{"--"}, Blocks: cBlock},
	{Name: "Lua", Exts: []string{".lua"}, Line: []string{"--"}, Blocks: [][2]string{{"--[[", "]]"}}},
	{Name: "Haskell", Exts: []string{".hs"}, Line: []string{"--"}, Blocks: [][2]string{{"{-", "-}"}}},
	{Name: "Clojure", Exts: []string{".clj", ".cljs", ".cljc", ".edn"}, Line: []string{";"}},
	{Name: "Lisp", Exts: []string{".lisp", ".el", ".scm"}, Line: []string{";"}},
	{Name: "Erlang", Exts: []string{".erl", ".hrl"}, Line: []string{"%"}},
	{Name: "TeX", Exts: []string{".tex", ".sty"}, Line: []string{"%"}},
	{Name: "Visual Basic", Exts: []string{".vb", ".vbs"}, Line: []string{"'"}},
	{Name: "HTML", Exts: []string{".html", ".htm", ".xhtml"}, Blocks: xmlBlck},
	{Name: "XML", Exts: []string{".xml", ".xsd", ".xsl", ".svg", ".csproj", ".fsproj", ".vbproj", ".props", ".targets", ".plist"}, Blocks: xmlBlck},
	{Name: "Vue", Exts: []string{".vue"}, Line: cLine, Blocks: [][2]string{{"<!--", "-->"}, {"/*", "*/"}}},
	{Name: "Svelte", Exts: []string{".svelte"}, Line: cLine, Blocks: [][2]string{{"<!--", "-->"}, {"/*", "*/"}}},
	{Name: "Markdown", Exts: []string{".md", ".markdown", ".mdx"}, Blocks: xmlBlck},
}

// Generated lock files are left out of the counts.
var lockFiles = map[string]bool{
	"package-lock.json": true, "npm-shrinkwrap.json": true, "yarn.lock": true, "pnpm-lock.yaml": true,
	"bun.lock": true, "Cargo.lock": true, "poetry.lock": true, "uv.lock": true, "Pipfile.lock": true,
	"composer.lock": true, "Gemfile.lock": true, "go.sum": true, "packages.lock.json": true,
	"pubspec.lock": true, "mix.lock": true, "flake.lock": true,
}

// Detect returns the language of a file from its name, or nil.
func Detect(path string) *Language {
	name := filepath.Base(path)
	if lockFiles[name] || strings.HasSuffix(name, ".min.js") || strings.HasSuffix(name, ".min.css") {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(name))
	for i := range Languages {
		l := &Languages[i]
		for _, n := range l.Names {
			if n == name {
				return l
			}
		}
	}
	if ext == "" {
		return nil
	}
	for i := range Languages {
		l := &Languages[i]
		for _, e := range l.Exts {
			if e == ext {
				return l
			}
		}
	}
	return nil
}
