// Package buildinfo identifies the running program.
package buildinfo

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

const wailsModule = "github.com/wailsapp/wails/v2"

// version is set by the linker, see Makefile.
var version string

// Info identifies one build. Unknown fields are empty.
type Info struct {
	Version  string `json:"version"`
	Commit   string `json:"commit"`
	Date     string `json:"date"`     // Commit date, RFC 3339.
	Modified bool   `json:"modified"` // Built with uncommitted changes.
	Go       string `json:"go"`
	Wails    string `json:"wails"`
	Platform string `json:"platform"`
}

// Read returns the version and what Go recorded in the program.
func Read() Info {
	build, ok := debug.ReadBuildInfo()
	if !ok {
		build = &debug.BuildInfo{}
	}
	return read(version, build)
}

func read(version string, build *debug.BuildInfo) Info {
	settings := map[string]string{}
	for _, setting := range build.Settings {
		settings[setting.Key] = setting.Value
	}
	info := Info{
		Version: version, Commit: settings["vcs.revision"], Date: settings["vcs.time"],
		Modified: settings["vcs.modified"] == "true",
		Go:       runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH,
	}
	info.Commit = info.Commit[:min(len(info.Commit), 12)]
	if info.Version == "" {
		info.Version = "development"
	}
	for _, module := range build.Deps {
		if module.Path == wailsModule {
			info.Wails = module.Version
		}
	}
	return info
}

func (i Info) String() string {
	if i.Commit == "" {
		return i.Version
	}
	if i.Modified {
		return fmt.Sprintf("%s (%s, modified)", i.Version, i.Commit)
	}
	return fmt.Sprintf("%s (%s)", i.Version, i.Commit)
}
