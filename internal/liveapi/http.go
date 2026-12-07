// Copyright 2026 IMDbPie Go contributors.
// Adapted for CineGo. SPDX-License-Identifier: Apache-2.0

package liveapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
)

func NewHandler(r *Runner, token, version string) http.Handler {
	semaphore := make(chan struct{}, 16)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, req *http.Request) {
		_ = WriteJSON(w, map[string]any{"ok": true, "service": "cinego-live", "version": version, "upstream_checked": false})
	})
	mux.HandleFunc("GET /v1/operations", func(w http.ResponseWriter, req *http.Request) {
		_ = WriteJSON(w, Operations())
	})
	mux.HandleFunc("POST /v1/execute", func(w http.ResponseWriter, req *http.Request) {
		select {
		case semaphore <- struct{}{}:
			defer func() { <-semaphore }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = WriteJSON(w, Envelope{Error: &ErrorPayload{Code: "busy", Message: "server is handling its maximum concurrent requests", Retryable: true}})
			return
		}
		if mediaType, _, err := mime.ParseMediaType(req.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			_ = WriteJSON(w, Failure("", invalid("Content-Type must be application/json")))
			return
		}
		in, err := DecodeInput(http.MaxBytesReader(w, req.Body, maxInputBytes))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = WriteJSON(w, Failure(in.Operation, err))
			return
		}
		result := r.Execute(req.Context(), in)
		w.WriteHeader(httpStatus(result))
		_ = WriteJSON(w, result)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if token != "" && req.URL.Path != "/healthz" {
			expected := sha256.Sum256([]byte("Bearer " + token))
			actual := sha256.Sum256([]byte(req.Header.Get("Authorization")))
			if subtle.ConstantTimeCompare(expected[:], actual[:]) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				w.WriteHeader(http.StatusUnauthorized)
				_ = WriteJSON(w, Envelope{Error: &ErrorPayload{Code: "unauthorized", Message: "valid bearer token required"}})
				return
			}
		}
		mux.ServeHTTP(w, req)
	})
}

func httpStatus(result Envelope) int {
	if result.OK {
		return http.StatusOK
	}
	if IsInputError(result.Error.Code) {
		return http.StatusBadRequest
	}
	if result.Error.Code == "not_found" {
		return http.StatusNotFound
	}
	if result.Error.Code == "timeout" {
		return http.StatusGatewayTimeout
	}
	if result.Error.Retryable {
		return http.StatusServiceUnavailable
	}
	return http.StatusBadGateway
}

func requireListenerToken(address, token string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return invalid("invalid listen address: " + err.Error())
	}
	ip := net.ParseIP(host)
	loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
	if !loopback && strings.TrimSpace(token) == "" {
		return invalid("set CINEGO_IMDB_API_TOKEN before listening outside loopback, or use --addr 127.0.0.1:8081")
	}
	return nil
}

func Serve(ctx context.Context, r *Runner, address, token, version string, stderr io.Writer) error {
	if err := requireListenerToken(address, token); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler: NewHandler(r, token, version), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 310 * time.Second,
		IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192,
		BaseContext: func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(listener) }()
	_, _ = fmt.Fprintf(stderr, "cinego live %s listening on %s\n", version, listener.Addr())
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
