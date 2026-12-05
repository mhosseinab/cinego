// Package tsv streams IMDb's gzipped, tab-separated dataset files.
//
// Per IMDb's description: the first line is a header, fields are separated by
// a tab, `\N` marks a missing value, and there is no quoting (a `"` is an
// ordinary character).
package tsv

import (
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Null is the marker IMDb uses for a missing value.
const Null = `\N`

// Reader yields one record at a time without buffering the file.
type Reader struct {
	f      *os.File
	gz     *gzip.Reader
	br     *bufio.Reader
	Header []string
	fields []string
	line   int
}

// Open opens a .tsv.gz file and reads its header.
func Open(path string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	r := &Reader{f: f, gz: gz, br: bufio.NewReaderSize(gz, 1<<20)}
	h, err := r.Next()
	if err != nil {
		_ = r.Close()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: empty file", path)
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	r.Header = append([]string(nil), h...)
	return r, nil
}

// Line is the 1-based line number of the last record returned.
func (r *Reader) Line() int { return r.line }

// Next returns the fields of the next line. The slice is reused by the next
// call. It returns io.EOF at the end.
func (r *Reader) Next() ([]string, error) {
	line, err := r.br.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || line == "") {
		return nil, err
	}
	r.line++
	line = strings.TrimSuffix(line, "\n")
	r.fields = r.fields[:0]
	for {
		i := strings.IndexByte(line, '\t')
		if i < 0 {
			r.fields = append(r.fields, line)
			break
		}
		r.fields = append(r.fields, line[:i])
		line = line[i+1:]
	}
	return r.fields, nil
}

// Close releases the file.
func (r *Reader) Close() error {
	return errors.Join(r.gz.Close(), r.f.Close())
}

// Str returns nil for `\N`, otherwise the string.
func Str(s string) any {
	if s == Null || s == "" {
		return nil
	}
	return s
}

// Int returns nil for `\N` or an unparsable value, otherwise the integer.
func Int(s string) any {
	if s == Null || s == "" {
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return n
}

// Float returns nil for `\N` or an unparsable value, otherwise the number.
func Float(s string) any {
	if s == Null || s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return f
}

// List splits a comma-separated array field; `\N` yields nil.
func List(s string) []string {
	if s == Null || s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// ID parses "tt0133093" / "nm0000206" into 133093 given the prefix.
func ID(s, prefix string) (int64, bool) {
	if !strings.HasPrefix(s, prefix) {
		return 0, false
	}
	n, err := strconv.ParseInt(s[len(prefix):], 10, 64)
	return n, err == nil && n >= 0
}
