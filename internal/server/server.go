// Package server is cinego's read-only HTTP API.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/mhosseinab/cinego/internal/store"
)

var (
	titleID = regexp.MustCompile(`^tt\d{7,10}$`)
	nameID  = regexp.MustCompile(`^nm\d{7,10}$`)
)

// Handler returns the API routes over a live database.
func Handler(live *store.Live, log *slog.Logger) http.Handler {
	s := &srv{live: live, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /titles/{id}", s.title)
	mux.HandleFunc("GET /names/{id}", s.name)
	mux.HandleFunc("GET /search/titles", s.searchTitles)
	mux.HandleFunc("GET /search/names", s.searchNames)
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusNotFound, "no such route")
	})
	return s.logged(mux)
}

type srv struct {
	live *store.Live
	log  *slog.Logger
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }

func (s *srv) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "query", r.URL.RawQuery,
			"status", sw.code, "ms", float64(time.Since(start).Microseconds())/1000)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *srv) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	s.log.Error("query failed", "path", r.URL.Path, "err", err)
	writeErr(w, http.StatusInternalServerError, "internal error")
}

func (s *srv) title(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !titleID.MatchString(id) {
		writeErr(w, http.StatusBadRequest, "id must match ^tt\\d{7,10}$")
		return
	}
	db, release := s.live.Acquire()
	defer release()
	t, err := db.GetTitle(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *srv) name(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !nameID.MatchString(id) {
		writeErr(w, http.StatusBadRequest, "id must match ^nm\\d{7,10}$")
		return
	}
	db, release := s.live.Acquire()
	defer release()
	n, err := db.GetName(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func intParam(r *http.Request, key string, min, max int) (int, bool) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= min && n <= max
}

func (s *srv) searchTitles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("q") == "" {
		writeErr(w, http.StatusBadRequest, "q is required")
		return
	}
	year, ok := intParam(r, "year", 1800, 3000)
	if !ok {
		writeErr(w, http.StatusBadRequest, "year must be an integer between 1800 and 3000")
		return
	}
	limit, ok := intParam(r, "limit", 1, 100)
	if !ok {
		writeErr(w, http.StatusBadRequest, "limit must be an integer between 1 and 100")
		return
	}
	db, release := s.live.Acquire()
	defer release()
	hits, err := db.SearchTitles(r.Context(), store.TitleQuery{Q: q.Get("q"), Kind: q.Get("kind"), Year: year, Limit: limit})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": hits})
}

func (s *srv) searchNames(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q == "" {
		writeErr(w, http.StatusBadRequest, "q is required")
		return
	}
	limit, ok := intParam(r, "limit", 1, 100)
	if !ok {
		writeErr(w, http.StatusBadRequest, "limit must be an integer between 1 and 100")
		return
	}
	db, release := s.live.Acquire()
	defer release()
	hits, err := db.SearchNames(r.Context(), q, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": hits})
}

func (s *srv) health(w http.ResponseWriter, r *http.Request) {
	db, release := s.live.Acquire()
	defer release()
	h, err := db.Health(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

// Run serves until ctx is cancelled, then shuts down gracefully.
func Run(ctx context.Context, addr string, h http.Handler, log *slog.Logger) error {
	hs := &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr)
		errc <- hs.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := hs.Shutdown(sctx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
