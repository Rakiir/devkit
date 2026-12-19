package licenses

import (
	"regexp"
	"strings"
)

// Unknown is the license of a package whose license could not be found or
// recognized.
const Unknown = "UNKNOWN"

var spdxLine = regexp.MustCompile(`(?m)SPDX-License-Identifier:\s*([A-Za-z0-9.+\-() ]+?)\s*(?:\*/|-->|$)`)

var spaces = regexp.MustCompile(`\s+`)

// rule recognizes a license text by phrases that all must appear.
type rule struct {
	id   string
	all  []string
	none []string // phrases that rule this license out
}

// rules are checked in order, so more specific licenses come first.
var rules = []rule{
	{id: "AGPL-3.0", all: []string{"gnu affero general public license"}},
	{id: "LGPL-3.0", all: []string{"gnu lesser general public license", "version 3"}},
	{id: "LGPL-2.1", all: []string{"gnu lesser general public license"}},
	{id: "LGPL-2.0", all: []string{"gnu library general public license"}},
	{id: "GPL-3.0", all: []string{"gnu general public license", "version 3"}},
	{id: "GPL-2.0", all: []string{"gnu general public license", "version 2"}},
	{id: "MPL-2.0", all: []string{"mozilla public license", "2.0"}},
	{id: "EPL-2.0", all: []string{"eclipse public license", "2.0"}},
	{id: "EPL-1.0", all: []string{"eclipse public license"}},
	{id: "Apache-2.0", all: []string{"apache license", "version 2.0"}},
	{id: "BSL-1.0", all: []string{"boost software license"}},
	{id: "Unlicense", all: []string{"this is free and unencumbered software released into the public domain"}},
	{id: "CC0-1.0", all: []string{"cc0"}},
	{id: "0BSD", all: []string{"permission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted"}, none: []string{"copyright notice and this permission notice appear in all copies"}},
	{id: "ISC", all: []string{"permission to use, copy, modify, and", "distribute this software for any purpose with or without fee is hereby granted"}},
	{id: "BSD-3-Clause", all: []string{"redistribution and use in source and binary forms", "neither the name"}},
	{id: "BSD-3-Clause", all: []string{"redistribution and use in source and binary forms", "names of its contributors may"}},
	{id: "BSD-2-Clause", all: []string{"redistribution and use in source and binary forms"}},
	{id: "MIT", all: []string{"permission is hereby granted, free of charge, to any person obtaining a copy"}},
	{id: "Zlib", all: []string{"altered source versions must be plainly marked as such"}},
	{id: "Python-2.0", all: []string{"python software foundation license"}},
	{id: "WTFPL", all: []string{"do what the fuck you want to"}},
}

// Identify returns the SPDX identifier of a license text, or Unknown. An
// "SPDX-License-Identifier:" line wins over the text.
func Identify(text string) string {
	if m := spdxLine.FindStringSubmatch(text); m != nil {
		return strings.TrimSpace(m[1])
	}
	t := strings.ToLower(spaces.ReplaceAllString(text, " "))
	t = strings.NewReplacer("“", `"`, "”", `"`, "’", "'").Replace(t)
	for _, r := range rules {
		if matchAll(t, r.all) && !matchAny(t, r.none) {
			return r.id
		}
	}
	return Unknown
}

func matchAll(t string, phrases []string) bool {
	for _, p := range phrases {
		if !strings.Contains(t, p) {
			return false
		}
	}
	return true
}

func matchAny(t string, phrases []string) bool {
	for _, p := range phrases {
		if strings.Contains(t, p) {
			return true
		}
	}
	return false
}

// aliases maps common non-SPDX names found in package metadata.
var aliases = map[string]string{
	"mit license":                           "MIT",
	"the mit license":                       "MIT",
	"expat":                                 "MIT",
	"apache 2.0":                            "Apache-2.0",
	"apache-2":                              "Apache-2.0",
	"apache 2":                              "Apache-2.0",
	"apache license 2.0":                    "Apache-2.0",
	"apache license, version 2.0":           "Apache-2.0",
	"apache software license":               "Apache-2.0",
	"asl 2.0":                               "Apache-2.0",
	"bsd":                                   "BSD",
	"bsd license":                           "BSD",
	"new bsd license":                       "BSD-3-Clause",
	"3-clause bsd license":                  "BSD-3-Clause",
	"simplified bsd license":                "BSD-2-Clause",
	"isc license":                           "ISC",
	"isc license (iscl)":                    "ISC",
	"mozilla public license 2.0 (mpl 2.0)":  "MPL-2.0",
	"gnu general public license v3 (gplv3)": "GPL-3.0",
	"gnu general public license v2 (gplv2)": "GPL-2.0",
	"gnu lesser general public license v3 (lgplv3)":        "LGPL-3.0",
	"gnu lesser general public license v2 (lgplv2)":        "LGPL-2.1",
	"gnu affero general public license v3":                 "AGPL-3.0",
	"python software foundation license":                   "Python-2.0",
	"the unlicense (unlicense)":                            "Unlicense",
	"public domain":                                        "Public-Domain",
	"cc0 1.0 universal (cc0 1.0) public domain dedication": "CC0-1.0",
}

// Normalize turns a license name from package metadata into an SPDX-like
// identifier when it is a well-known alias; other values are kept.
func Normalize(name string) string {
	n := strings.TrimSpace(name)
	if n == "" || strings.EqualFold(n, "unknown") {
		return Unknown
	}
	if a, ok := aliases[strings.ToLower(n)]; ok {
		return a
	}
	return n
}
