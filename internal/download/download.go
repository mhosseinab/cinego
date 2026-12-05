// Package download fetches IMDb dataset files with conditional requests and
// resumable, atomic writes.
package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is IMDb's dataset host.
const DefaultBaseURL = "https://datasets.imdbws.com/"

// Validators are what the server told us about a file.
type Validators struct {
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
	Size         int64  `json:"size,omitempty"`
}

// Result describes one file fetch.
type Result struct {
	File    string `json:"file"`
	Changed bool   `json:"changed"`
	Resumed bool   `json:"resumed,omitempty"`
	Bytes   int64  `json:"bytes"` // bytes transferred
}

// Client downloads files into Dir.
type Client struct {
	BaseURL string
	Dir     string
	HTTP    *http.Client
	Logger  *slog.Logger
}

func (c *Client) log() *slog.Logger {
	if c.Logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return c.Logger
}

func readJSON(p string, v any) bool {
	b, err := os.ReadFile(p)
	return err == nil && json.Unmarshal(b, v) == nil
}

func writeJSON(p string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func validatorsFrom(resp *http.Response, size int64) Validators {
	return Validators{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified"), Size: size}
}

// Fetch downloads one file (e.g. "title.ratings.tsv.gz"). It skips the
// transfer when the server reports the file unchanged, resumes a partial
// download when the server still has the same version, and only renames the
// result into place once complete.
func (c *Client) Fetch(ctx context.Context, file string) (Result, error) {
	res := Result{File: file}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return res, err
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	url := strings.TrimSuffix(base, "/") + "/" + file
	final := filepath.Join(c.Dir, file)
	metaPath := final + ".meta.json"
	part := final + ".part"
	partMeta := part + ".meta.json"

	var have Validators
	_, finalErr := os.Stat(final)
	haveFinal := finalErr == nil && readJSON(metaPath, &have)

	var pv Validators
	var offset int64
	if fi, err := os.Stat(part); err == nil && readJSON(partMeta, &pv) && (pv.ETag != "" || pv.LastModified != "") {
		offset = fi.Size()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return res, err
	}
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
		if pv.ETag != "" {
			req.Header.Set("If-Range", pv.ETag)
		} else {
			req.Header.Set("If-Range", pv.LastModified)
		}
	} else if haveFinal {
		if have.ETag != "" {
			req.Header.Set("If-None-Match", have.ETag)
		}
		if have.LastModified != "" {
			req.Header.Set("If-Modified-Since", have.LastModified)
		}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return res, err
	}
	defer func() { _ = resp.Body.Close() }()

	var out *os.File
	switch resp.StatusCode {
	case http.StatusNotModified:
		c.log().Info("unchanged, skipped", "file", file)
		return res, nil
	case http.StatusOK:
		v := validatorsFrom(resp, resp.ContentLength)
		if haveFinal && sameVersion(have, v) {
			// Server ignored the conditional headers but it is the same file.
			c.log().Info("unchanged, skipped", "file", file, "etag", v.ETag)
			_ = os.Remove(part)
			_ = os.Remove(partMeta)
			return res, nil
		}
		if err := writeJSON(partMeta, v); err != nil {
			return res, err
		}
		pv, offset = v, 0
		out, err = os.Create(part)
	case http.StatusPartialContent:
		start, total, perr := parseContentRange(resp.Header.Get("Content-Range"))
		if perr != nil || start != offset {
			return res, fmt.Errorf("%s: bad Content-Range %q for offset %d", file, resp.Header.Get("Content-Range"), offset)
		}
		pv.Size = total
		res.Resumed = true
		c.log().Info("resuming download", "file", file, "offset", offset)
		out, err = os.OpenFile(part, os.O_WRONLY|os.O_APPEND, 0o644)
	case http.StatusRequestedRangeNotSatisfiable:
		// The partial file is stale or already complete but unverified: start over.
		_ = os.Remove(part)
		_ = os.Remove(partMeta)
		return c.Fetch(ctx, file)
	default:
		return res, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	if err != nil {
		return res, err
	}
	n, err := io.Copy(out, resp.Body)
	res.Bytes = n
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return res, fmt.Errorf("%s: interrupted after %d bytes (will resume): %w", file, offset+n, err)
	}
	fi, err := os.Stat(part)
	if err != nil {
		return res, err
	}
	if pv.Size > 0 && fi.Size() != pv.Size {
		return res, fmt.Errorf("%s: got %d bytes, want %d (will resume)", file, fi.Size(), pv.Size)
	}
	pv.Size = fi.Size()
	if err := os.Rename(part, final); err != nil {
		return res, err
	}
	if err := writeJSON(metaPath, pv); err != nil {
		return res, err
	}
	_ = os.Remove(partMeta)
	res.Changed = true
	c.log().Info("downloaded", "file", file, "bytes", pv.Size, "resumed", res.Resumed)
	return res, nil
}

func sameVersion(a, b Validators) bool {
	if a.ETag != "" && b.ETag != "" {
		return a.ETag == b.ETag
	}
	return a.LastModified != "" && a.LastModified == b.LastModified && (b.Size <= 0 || a.Size == b.Size)
}

// parseContentRange parses "bytes 100-199/200".
func parseContentRange(s string) (start, total int64, err error) {
	s, ok := strings.CutPrefix(s, "bytes ")
	if !ok {
		return 0, 0, errors.New("not a byte range")
	}
	rng, tot, ok := strings.Cut(s, "/")
	if !ok {
		return 0, 0, errors.New("missing total")
	}
	first, _, ok := strings.Cut(rng, "-")
	if !ok {
		return 0, 0, errors.New("missing range")
	}
	if start, err = strconv.ParseInt(first, 10, 64); err != nil {
		return 0, 0, err
	}
	if tot == "*" {
		return start, -1, nil
	}
	total, err = strconv.ParseInt(tot, 10, 64)
	return start, total, err
}

// NewHTTPClient returns a client with sane timeouts for large transfers.
func NewHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 60 * time.Second
	return &http.Client{Transport: tr}
}
