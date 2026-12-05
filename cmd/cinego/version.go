package main

import (
	"runtime/debug"
)

// version is set at link time by release and Makefile builds:
// -ldflags "-X main.version=v1.2.3".
var version = "dev"

// buildVersion returns the version to report. A stamped version wins. Otherwise
// it uses what the Go toolchain embedded: the module version for
// `go install github.com/mhosseinab/cinego/cmd/cinego@v1.2.3`, or the git
// commit for a plain `go build` in a checkout.
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	return resolveVersion(version, info)
}

func resolveVersion(stamped string, info *debug.BuildInfo) string {
	if stamped != "" && stamped != "dev" {
		return stamped
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var rev string
	var modified bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev == "" {
		return "dev"
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if modified {
		return "dev (" + rev + ", modified)"
	}
	return "dev (" + rev + ")"
}
