package buildinfo

import (
	"runtime"
	"runtime/debug"
	"testing"
)

func TestGetHasDefaults(t *testing.T) {
	info := Get()
	if info.Version == "" || info.Commit == "" || info.Date == "" {
		t.Errorf("fields must never be empty: %+v", info)
	}
	if info.Platform != runtime.GOOS+"/"+runtime.GOARCH {
		t.Errorf("platform = %q", info.Platform)
	}
}

func TestFillFromBuildInfo(t *testing.T) {
	bi := &debug.BuildInfo{
		Main: debug.Module{Version: "v1.2.3"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc123"},
			{Key: "vcs.time", Value: "2026-01-01T00:00:00Z"},
		},
	}
	var info Info
	fillFromBuildInfo(&info, bi)
	if info.Version != "v1.2.3" || info.Commit != "abc123" || info.Date != "2026-01-01T00:00:00Z" {
		t.Errorf("got %+v", info)
	}

	injected := Info{Version: "v9.9.9", Commit: "fixed"}
	fillFromBuildInfo(&injected, bi)
	if injected.Version != "v9.9.9" || injected.Commit != "fixed" {
		t.Errorf("link-time values must win: %+v", injected)
	}

	var devel Info
	fillFromBuildInfo(&devel, &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}})
	if devel.Version != "" {
		t.Errorf("(devel) should be ignored, got %q", devel.Version)
	}
}
