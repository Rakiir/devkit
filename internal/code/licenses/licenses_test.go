package licenses

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mitText = `MIT License

Copyright (c) 2026 Someone

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction.`

const apacheText = `                                 Apache License
                           Version 2.0, January 2004
                        http://www.apache.org/licenses/`

const bsd3Text = `Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:
3. Neither the name of the copyright holder nor the names of its contributors`

func TestIdentify(t *testing.T) {
	for text, want := range map[string]string{
		mitText:    "MIT",
		apacheText: "Apache-2.0",
		bsd3Text:   "BSD-3-Clause",
		"Redistribution and use in source and binary forms, with or without modification": "BSD-2-Clause",
		"GNU GENERAL PUBLIC LICENSE\n Version 3, 29 June 2007":                            "GPL-3.0",
		"GNU LESSER GENERAL PUBLIC LICENSE\n Version 3":                                   "LGPL-3.0",
		"GNU AFFERO GENERAL PUBLIC LICENSE Version 3":                                     "AGPL-3.0",
		"Mozilla Public License Version 2.0":                                              "MPL-2.0",
		"This is free and unencumbered software released into the public domain.":         "Unlicense",
		"ISC License\n\nPermission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted, provided that the above copyright notice and this permission notice appear in all copies.": "ISC",
		"// SPDX-License-Identifier: MIT OR Apache-2.0\n": "MIT OR Apache-2.0",
		"All rights reserved.":                            Unknown,
	} {
		if got := Identify(text); got != want {
			t.Errorf("Identify(%.40q) = %s, want %s", text, got, want)
		}
	}
	if Normalize("Apache Software License") != "Apache-2.0" || Normalize("") != Unknown || Normalize("Custom") != "Custom" {
		t.Error("Normalize")
	}
}

func TestPolicy(t *testing.T) {
	deny := Policy{Deny: []string{"GPL-*", "AGPL-*"}}
	allow := Policy{Allow: []string{"MIT", "Apache-2.0", "BSD-*", "ISC"}}
	tests := []struct {
		p       Policy
		license string
		ok      bool
	}{
		{deny, "MIT", true},
		{deny, "GPL-3.0", false},
		{deny, "GPL-3.0-or-later", false},
		{deny, "MIT OR GPL-3.0", true},
		{deny, "MIT AND GPL-2.0-only", false},
		{deny, "(Apache-2.0 WITH LLVM-exception OR GPL-2.0)", true},
		{deny, Unknown, true},
		{allow, "MIT", true},
		{allow, "bsd-3-clause", true},
		{allow, "MPL-2.0", false},
		{allow, "MPL-2.0 OR Apache-2.0", true},
		{allow, Unknown, false},
		{Policy{}, "GPL-3.0", true},
	}
	for _, tt := range tests {
		if got := tt.p.Check(tt.license); (got == "") != tt.ok {
			t.Errorf("%+v.Check(%q) = %q, want ok=%v", tt.p, tt.license, got, tt.ok)
		}
	}
	if (Policy{Deny: []string{"["}}).Validate() == nil {
		t.Error("bad pattern accepted")
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScan(t *testing.T) {
	dir := t.TempDir()
	cache := t.TempDir()
	cargo := t.TempDir()
	write(t, filepath.Join(dir, "LICENSE"), mitText)
	write(t, filepath.Join(dir, "package.json"), `{"name":"app","license":"MIT","dependencies":{"left-pad":"1","@scope/x":"1","nolicense":"1"}}`)
	write(t, filepath.Join(dir, "node_modules", "left-pad", "package.json"), `{"name":"left-pad","version":"1.3.0","license":"WTFPL"}`)
	write(t, filepath.Join(dir, "node_modules", "@scope", "x", "package.json"), `{"name":"@scope/x","version":"2.0.0","licenses":[{"type":"MIT"},{"type":"Apache-2.0"}]}`)
	write(t, filepath.Join(dir, "node_modules", "nolicense", "package.json"), `{"name":"nolicense","version":"0.1.0"}`)
	write(t, filepath.Join(dir, "node_modules", "nolicense", "LICENSE.md"), bsd3Text)
	write(t, filepath.Join(dir, "go.mod"), "module example.com/app\n\ngo 1.22\n\nrequire github.com/BurntSushi/toml v1.6.0\nrequire golang.org/x/missing v0.1.0\n")
	write(t, filepath.Join(cache, "github.com", "!burnt!sushi", "toml@v1.6.0", "COPYING"), mitText)
	write(t, filepath.Join(dir, ".venv", "pyvenv.cfg"), "home = /usr/bin\n")
	write(t, filepath.Join(dir, ".venv", "lib", "python3.12", "site-packages", "requests-2.32.0.dist-info", "METADATA"),
		"Metadata-Version: 2.1\nName: requests\nVersion: 2.32.0\nLicense: Apache 2.0\n\nbody\n")
	write(t, filepath.Join(dir, ".venv", "lib", "python3.12", "site-packages", "attrs-24.0.dist-info", "METADATA"),
		"Metadata-Version: 2.4\nName: attrs\nVersion: 24.0\nLicense-Expression: MIT\n")
	write(t, filepath.Join(dir, ".venv", "lib", "python3.12", "site-packages", "old-1.0.dist-info", "METADATA"),
		"Name: old\nVersion: 1.0\nClassifier: License :: OSI Approved :: BSD License\n")
	write(t, filepath.Join(dir, "vendor", "composer", "installed.json"), `{"packages":[{"name":"monolog/monolog","version":"v3.5.0","license":["MIT"]}]}`)
	write(t, filepath.Join(dir, "Cargo.toml"), "[package]\nname = \"app\"\nlicense = \"MIT\"\n\n[dependencies]\nserde = \"1\"\n")
	write(t, filepath.Join(dir, "Cargo.lock"), "[[package]]\nname = \"app\"\nversion = \"0.1.0\"\n\n[[package]]\nname = \"serde\"\nversion = \"1.0.200\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\n")
	write(t, filepath.Join(cargo, "registry", "src", "index.crates.io-xyz", "serde-1.0.200", "Cargo.toml"), "[package]\nname = \"serde\"\nlicense = \"MIT OR Apache-2.0\"\n")

	res, err := Scan(context.Background(), dir, Options{GoModCache: cache, CargoHome: cargo})
	if err != nil {
		t.Fatal(err)
	}
	var proj []string
	for _, p := range res.Project {
		proj = append(proj, p.License+"@"+filepath.Base(p.Source))
	}
	if strings.Join(proj, ",") != "MIT@LICENSE,MIT@package.json,MIT@Cargo.toml" {
		t.Errorf("project = %v", proj)
	}
	got := map[string]string{}
	for _, p := range res.Packages {
		got[p.Ecosystem+":"+p.Name] = p.License
	}
	want := map[string]string{
		"npm:left-pad": "WTFPL", "npm:@scope/x": "(MIT OR Apache-2.0)", "npm:nolicense": "BSD-3-Clause",
		"go:github.com/BurntSushi/toml": "MIT", "go:golang.org/x/missing": Unknown,
		"pypi:requests": "Apache-2.0", "pypi:attrs": "MIT", "pypi:old": "BSD",
		"composer:monolog/monolog": "MIT", "cargo:serde": "MIT OR Apache-2.0",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %q, want %q", k, got[k], w)
		}
	}
	for _, p := range res.Packages {
		if p.NotInstalled != (p.Name == "golang.org/x/missing") {
			t.Errorf("%s: NotInstalled = %v", p.Name, p.NotInstalled)
		}
	}
	if len(res.Packages) != len(want) || len(res.Missing) != 0 {
		t.Errorf("packages = %v, missing = %v", got, res.Missing)
	}

	// Without installed dependencies, the ecosystems are reported missing.
	bare := t.TempDir()
	write(t, filepath.Join(bare, "package.json"), `{"dependencies":{"x":"1"}}`)
	write(t, filepath.Join(bare, "go.mod"), "module m\n\nrequire example.com/y v1.0.0\n")
	res, _ = Scan(context.Background(), bare, Options{GoModCache: cache})
	if strings.Join(res.Missing, ",") != "npm,go" || len(res.Project) != 0 {
		t.Errorf("bare: %+v", res)
	}
	if _, err := Scan(context.Background(), filepath.Join(dir, "LICENSE"), Options{}); err == nil {
		t.Error("want error for a file")
	}
}
