package main

import (
	"runtime/debug"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	vcs := func(rev, mod string) []debug.BuildSetting {
		return []debug.BuildSetting{{Key: "vcs.revision", Value: rev}, {Key: "vcs.modified", Value: mod}}
	}
	cases := []struct {
		name, stamped string
		info          debug.BuildInfo
		want          string
	}{
		{"release build wins", "v0.1.1", debug.BuildInfo{Main: debug.Module{Version: "v9.9.9"}}, "v0.1.1"},
		{"go install @version", "dev", debug.BuildInfo{Main: debug.Module{Version: "v0.1.1"}}, "v0.1.1"},
		{"go install @pseudo", "dev", debug.BuildInfo{Main: debug.Module{Version: "v0.1.2-0.20261206120000-6e4b05d1a2b3"}}, "v0.1.2-0.20261206120000-6e4b05d1a2b3"},
		{"go build in checkout", "dev", debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: vcs("6e4b05d1a2b3c4d5", "false")}, "dev (6e4b05d)"},
		{"dirty checkout", "dev", debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: vcs("6e4b05d1a2b3c4d5", "true")}, "dev (6e4b05d, modified)"},
		{"no info at all", "dev", debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "dev"},
	}
	for _, c := range cases {
		if got := resolveVersion(c.stamped, &c.info); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
