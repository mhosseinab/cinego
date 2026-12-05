package main

import (
	"runtime/debug"
	"testing"
)

func TestParseBytes(t *testing.T) {
	ok := map[string]int64{
		"1.5GiB": 1536 << 20, "1536MiB": 1536 << 20, "1GiB": 1 << 30, "800MB": 800e6,
		"512KiB": 512 << 10, "1073741824": 1 << 30, " 2 GiB ": 2 << 30, "100B": 100,
	}
	for in, want := range ok {
		if got, err := parseBytes(in); err != nil || got != want {
			t.Errorf("parseBytes(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "-1GiB", "0", "1.5XB", "GiB", "NaN"} {
		if _, err := parseBytes(in); err == nil {
			t.Errorf("parseBytes(%q) should fail", in)
		}
	}
}

func TestMemoryLimitFlag(t *testing.T) {
	prev := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(prev)
	// The flag is applied before the command runs, even one that then fails.
	_, _ = run(t, "--memory-limit", "1.5GiB", "get", "title", "tt0133093", "--db", "sqlite://"+t.TempDir()+"/none.db")
	if got := debug.SetMemoryLimit(-1); got != 1536<<20 {
		t.Fatalf("memory limit = %d", got)
	}
	if _, err := run(t, "--memory-limit", "lots", "search", "title", "x"); err == nil {
		t.Fatal("invalid --memory-limit must fail")
	}
}
