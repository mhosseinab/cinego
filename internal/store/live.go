package store

import (
	"log/slog"
	"os"
	"sync"
)

// Live serves queries from a database path and follows atomic swaps: when the
// file at the path is replaced (by rename), the next Acquire opens the new
// file; the old one is closed once its in-flight queries finish.
type Live struct {
	path string
	log  *slog.Logger
	mu   sync.RWMutex
	cur  *handle
}

type handle struct {
	db   *DB
	info os.FileInfo
	refs sync.WaitGroup
}

// OpenLive opens path read-only and follows later swaps.
func OpenLive(path string, log *slog.Logger) (*Live, error) {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	l := &Live{path: path, log: log}
	h, err := l.open()
	if err != nil {
		return nil, err
	}
	l.cur = h
	return l, nil
}

func (l *Live) open() (*handle, error) {
	// Stat before opening: if a swap lands in between, the stale info makes the
	// next Acquire reopen, which is safe.
	fi, err := os.Stat(l.path)
	if err != nil {
		return nil, err
	}
	db, err := OpenReadOnly(l.path)
	if err != nil {
		return nil, err
	}
	return &handle{db: db, info: fi}, nil
}

// Acquire returns the current database and a release func that must be called.
func (l *Live) Acquire() (*DB, func()) {
	if fi, err := os.Stat(l.path); err == nil {
		l.mu.RLock()
		same := os.SameFile(fi, l.cur.info) && fi.ModTime().Equal(l.cur.info.ModTime())
		l.mu.RUnlock()
		if !same {
			l.reload()
		}
	}
	l.mu.RLock()
	h := l.cur
	h.refs.Add(1)
	l.mu.RUnlock()
	return h.db, h.refs.Done
}

func (l *Live) reload() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if fi, err := os.Stat(l.path); err == nil && os.SameFile(fi, l.cur.info) && fi.ModTime().Equal(l.cur.info.ModTime()) {
		return // another goroutine already reloaded
	}
	h, err := l.open()
	if err != nil {
		l.log.Error("reopen database failed; serving previous version", "path", l.path, "err", err)
		return
	}
	old := l.cur
	l.cur = h
	l.log.Info("database reloaded", "path", l.path)
	go func() {
		old.refs.Wait()
		_ = old.db.Close()
	}()
}

// Close closes the current database.
func (l *Live) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cur.refs.Wait()
	return l.cur.db.Close()
}
