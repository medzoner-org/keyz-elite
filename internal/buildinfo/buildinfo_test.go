package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestRead(t *testing.T) {
	build := &debug.BuildInfo{
		Deps: []*debug.Module{{Path: wailsModule, Version: "v2.1.0"}},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "0123456789abcdef"},
			{Key: "vcs.time", Value: "2026-12-27T12:00:00Z"},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	info := read("0.6.0", build)
	if info.Commit != "0123456789ab" || info.Wails != "v2.1.0" || info.Date == "" || info.Go == "" || info.Platform == "" {
		t.Fatalf("%+v", info)
	}
	if got := info.String(); got != "0.6.0 (0123456789ab, modified)" {
		t.Fatal(got)
	}
	if got := read("", &debug.BuildInfo{}).String(); got != "development" {
		t.Fatal(got)
	}
}
