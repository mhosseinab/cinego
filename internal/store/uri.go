package store

import (
	"errors"
	"fmt"
	"strings"
)

// ErrPostgresUnsupported is returned for postgres:// URIs: this build is SQLite-only.
var ErrPostgresUnsupported = errors.New("postgres:// is not supported by this build; use sqlite:///path.db")

// PathFromURI turns a --db URI into a SQLite file path. Accepted:
// sqlite:///abs/path.db, sqlite://rel/path.db, sqlite:path.db and a bare path.
func PathFromURI(uri string) (string, error) {
	switch {
	case strings.HasPrefix(uri, "postgres://"), strings.HasPrefix(uri, "postgresql://"):
		return "", ErrPostgresUnsupported
	case strings.HasPrefix(uri, "sqlite://"):
		uri = strings.TrimPrefix(uri, "sqlite://")
	case strings.HasPrefix(uri, "sqlite:"):
		uri = strings.TrimPrefix(uri, "sqlite:")
	case strings.Contains(uri, "://"):
		return "", fmt.Errorf("unsupported database URI %q", uri)
	}
	if uri == "" {
		return "", errors.New("empty database path")
	}
	return uri, nil
}
