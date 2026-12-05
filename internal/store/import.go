package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"modernc.org/sqlite"

	"github.com/mhosseinab/cinego/internal/normalize"
	"github.com/mhosseinab/cinego/internal/tsv"
)

var registerOnce sync.Once

func registerFuncs() {
	registerOnce.Do(func() {
		err := sqlite.RegisterDeterministicScalarFunction("cinego_fold", 1,
			func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
				switch v := args[0].(type) {
				case string:
					return normalize.Fold(v), nil
				case []byte:
					return normalize.Fold(string(v)), nil
				default:
					return nil, nil
				}
			})
		if err != nil {
			panic(err)
		}
	})
}

// DefaultCacheMiB is the import's SQLite page cache when none is given.
const DefaultCacheMiB = 256

// FileReport is the outcome for one dataset file.
type FileReport struct {
	File     string        `json:"file"`
	Rows     int64         `json:"rows"`
	Skipped  int64         `json:"skipped,omitempty"`
	Copied   bool          `json:"copied,omitempty"` // carried over from the previous database
	Duration time.Duration `json:"duration"`
}

// ImportOptions controls Import.
type ImportOptions struct {
	Dir       string
	DBPath    string
	Only      []string
	BatchRows int // rows per transaction; default 200000
	// CacheMiB is SQLite's page cache for the import connection, in MiB
	// (default 256). It is C-side memory: GOMEMLIMIT does not cover it.
	CacheMiB int
	Logger   *slog.Logger
}

// Import loads the dataset files from Dir into a fresh database next to
// DBPath, then renames it over DBPath. Readers holding the old file keep a
// complete view; new opens see the new one. Datasets not selected by Only are
// copied from the existing database, if any.
func Import(ctx context.Context, o ImportOptions) ([]FileReport, error) {
	registerFuncs()
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if o.BatchRows <= 0 {
		o.BatchRows = 200000
	}
	if o.CacheMiB <= 0 {
		o.CacheMiB = DefaultCacheMiB
	}
	log.Info("import started", "dir", o.Dir, "db", o.DBPath, "sqlite_cache_mib", o.CacheMiB)
	selected, err := Select(o.Only)
	if err != nil {
		return nil, err
	}
	for _, d := range selected {
		if _, err := os.Stat(filepath.Join(o.Dir, d.FileName())); err != nil {
			return nil, fmt.Errorf("dataset %s: %w", d.Name, err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(o.DBPath), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(o.DBPath), "."+filepath.Base(o.DBPath)+".importing-*")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()

	db, err := sql.Open("sqlite", "file:"+tmpPath+
		"?_pragma=journal_mode(OFF)&_pragma=synchronous(OFF)&_pragma=cache_size(-"+strconv.Itoa(o.CacheMiB*1024)+")&_pragma=locking_mode(EXCLUSIVE)&_pragma=temp_store(FILE)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	defer func() { _ = db.Close() }()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, schemaTables+schemaSearchTables); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}

	_, oldErr := os.Stat(o.DBPath)
	haveOld := oldErr == nil
	if haveOld {
		if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS old", "file:"+o.DBPath+"?mode=ro"); err != nil {
			return nil, fmt.Errorf("attach previous database: %w", err)
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	var reports []FileReport
	for _, d := range Datasets {
		start := time.Now()
		var rep FileReport
		if slices.ContainsFunc(selected, func(s Dataset) bool { return s.Name == d.Name }) {
			rep, err = loadFile(ctx, conn, o, d)
			if err != nil {
				return nil, err
			}
			if _, err := conn.ExecContext(ctx, "INSERT INTO file_counts VALUES (?, ?, ?)", d.Name, rep.Rows, now); err != nil {
				return nil, err
			}
		} else if haveOld {
			rep, err = copyFromOld(ctx, conn, d)
			if err != nil {
				return nil, fmt.Errorf("copy %s from previous database: %w", d.Name, err)
			}
			if q := searchFallback[d.Name]; q != "" {
				if _, err := conn.ExecContext(ctx, q); err != nil {
					return nil, fmt.Errorf("search text for copied %s: %w", d.Name, err)
				}
			}
		} else {
			continue
		}
		rep.Duration = time.Since(start).Round(time.Millisecond)
		log.Info("dataset loaded", "file", rep.File, "rows", rep.Rows, "skipped", rep.Skipped, "copied", rep.Copied, "seconds", rep.Duration.Seconds())
		reports = append(reports, rep)
	}
	if haveOld {
		if _, err := conn.ExecContext(ctx, "DETACH DATABASE old"); err != nil {
			return nil, err
		}
	}

	for _, step := range []struct{ name, sql string }{
		{"indexes", schemaIndexes},
		{"popularity", schemaPopularity},
		{"search", schemaSearch},
		{"analyze", schemaAnalyze},
	} {
		t := time.Now()
		if _, err := conn.ExecContext(ctx, step.sql); err != nil {
			return nil, fmt.Errorf("%s: %w", step.name, err)
		}
		log.Info("post-load step done", "step", step.name, "seconds", time.Since(t).Round(time.Millisecond).Seconds())
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO meta VALUES ('imported_at', ?), ('schema_version', '1')",
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	if err := db.Close(); err != nil {
		return nil, err
	}
	if err := syncFile(tmpPath); err != nil {
		return nil, err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil { // CreateTemp makes it 0600
		return nil, err
	}
	if err := os.Rename(tmpPath, o.DBPath); err != nil {
		return nil, err
	}
	ok = true
	_ = syncFile(filepath.Dir(o.DBPath))
	log.Info("database swapped in", "path", o.DBPath)
	return reports, nil
}

// searchFallback fills the search tables for a dataset copied from the
// previous database, where the loader did not see its rows.
var searchFallback = map[string]string{
	"title.basics": stageFromTitles,
	"title.akas":   stageFromAkas,
	"name.basics":  namesFromNames,
}

func syncFile(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	err = f.Sync()
	return errors.Join(err, f.Close())
}

func copyFromOld(ctx context.Context, conn *sql.Conn, d Dataset) (FileReport, error) {
	rep := FileReport{File: d.Name, Copied: true}
	for _, t := range d.Tables {
		if _, err := conn.ExecContext(ctx, "INSERT INTO main."+t+" SELECT * FROM old."+t); err != nil {
			return rep, err
		}
	}
	var at string
	err := conn.QueryRowContext(ctx, "SELECT rows, imported_at FROM old.file_counts WHERE file = ?", d.Name).Scan(&rep.Rows, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return rep, nil
	}
	if err != nil {
		return rep, err
	}
	_, err = conn.ExecContext(ctx, "INSERT INTO file_counts VALUES (?, ?, ?)", d.Name, rep.Rows, at)
	return rep, err
}

// batch accumulates rows for one table and flushes multi-row INSERTs.
type batch struct {
	conn    *sql.Conn
	table   string
	ncols   int
	perStmt int
	full    *sql.Stmt
	args    []any
	tx      *sql.Tx
	stmt    *sql.Stmt
}

func (b *batch) sqlFor(rows int) string {
	row := "(" + strings.TrimSuffix(strings.Repeat("?,", b.ncols), ",") + ")"
	verb := "INSERT OR IGNORE INTO "
	if b.table == "title_stage" || b.table == "name_search" {
		verb = "INSERT INTO " // FTS5 and the stage take no conflict clause
	}
	return verb + b.table + " VALUES " + strings.TrimSuffix(strings.Repeat(row+",", rows), ",")
}

func (b *batch) add(ctx context.Context, vals ...any) error {
	b.args = append(b.args, vals...)
	if len(b.args) >= b.ncols*b.perStmt {
		return b.flush(ctx)
	}
	return nil
}

func (b *batch) flush(ctx context.Context) error {
	if len(b.args) == 0 {
		return nil
	}
	rows := len(b.args) / b.ncols
	var err error
	if rows == b.perStmt {
		if b.stmt == nil {
			b.stmt = b.tx.StmtContext(ctx, b.full)
		}
		_, err = b.stmt.ExecContext(ctx, b.args...)
	} else {
		_, err = b.tx.ExecContext(ctx, b.sqlFor(rows), b.args...)
	}
	b.args = b.args[:0]
	return err
}

type loader struct {
	ctx     context.Context
	conn    *sql.Conn
	batches map[string]*batch
	tx      *sql.Tx
}

func (l *loader) begin() error {
	tx, err := l.conn.BeginTx(l.ctx, nil)
	if err != nil {
		return err
	}
	l.tx = tx
	for _, b := range l.batches {
		b.tx, b.stmt = tx, nil
	}
	return nil
}

func (l *loader) commit() error {
	for _, b := range l.batches {
		if err := b.flush(l.ctx); err != nil {
			return err
		}
	}
	return l.tx.Commit()
}

var tableCols = map[string]int{
	"titles": 9, "akas": 8, "ratings": 3, "episodes": 4, "crew": 4,
	"principals": 6, "names": 6, "known_for": 3,
	"title_stage": 2, "name_search": 2,
}

// rec is one row for one table, produced by the parser goroutine.
type rec struct {
	table string
	vals  []any
}

// chunk is a group of parsed lines handed from the parser to the writer.
type chunk struct {
	recs    []rec
	rows    int64
	skipped int64
	err     error
}

const chunkLines = 4096

// parse reads, converts and folds records on its own goroutine, so that
// decompression, parsing and text folding overlap with SQLite writes.
func parse(ctx context.Context, r *tsv.Reader, d Dataset, path string, out chan<- chunk) {
	defer close(out)
	c := &converter{}
	cur := chunk{}
	send := func() bool {
		select {
		case out <- cur:
			cur = chunk{recs: make([]rec, 0, len(cur.recs))}
			return true
		case <-ctx.Done():
			return false
		}
	}
	lines := 0
	for {
		f, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cur.err = fmt.Errorf("%s line %d: %w", path, r.Line(), err)
			send()
			return
		}
		if len(f) != len(d.Header) {
			cur.skipped++
		} else if c.convert(&cur, d.Name, f) {
			cur.rows++
		} else {
			cur.skipped++
		}
		if lines++; lines%chunkLines == 0 && !send() {
			return
		}
	}
	send()
}

func loadFile(ctx context.Context, conn *sql.Conn, o ImportOptions, d Dataset) (rep FileReport, err error) {
	rep = FileReport{File: d.Name}
	path := filepath.Join(o.Dir, d.FileName())
	r, err := tsv.Open(path)
	if err != nil {
		return rep, err
	}
	defer func() { _ = r.Close() }()
	if !slices.Equal(r.Header, d.Header) {
		return rep, fmt.Errorf("%s: unexpected header %v, want %v", path, r.Header, d.Header)
	}
	l := &loader{ctx: ctx, conn: conn, batches: map[string]*batch{}}
	for _, t := range append(slices.Clone(d.Tables), searchTables[d.Name]...) {
		b := &batch{conn: conn, table: t, ncols: tableCols[t]}
		b.perStmt = 32000 / b.ncols / 10 // well under SQLite's 32766 variable limit
		b.full, err = conn.PrepareContext(ctx, b.sqlFor(b.perStmt))
		if err != nil {
			return rep, err
		}
		defer func() { _ = b.full.Close() }()
		l.batches[t] = b
	}

	pctx, cancel := context.WithCancel(ctx)
	chunks := make(chan chunk, 8)
	go parse(pctx, r, d, path, chunks)
	defer func() {
		cancel()
		for range chunks { // let the parser exit before the reader is closed
		}
	}()

	if err := l.begin(); err != nil {
		return rep, err
	}
	defer func() {
		if err != nil {
			_ = l.tx.Rollback()
		}
	}()
	var inTx int64
	for c := range chunks {
		if c.err != nil {
			return rep, c.err
		}
		for _, x := range c.recs {
			if err := l.batches[x.table].add(ctx, x.vals...); err != nil {
				return rep, err
			}
		}
		rep.Rows += c.rows
		rep.Skipped += c.skipped
		if inTx += c.rows; inTx >= int64(o.BatchRows) {
			if err := l.commit(); err != nil {
				return rep, err
			}
			if err := ctx.Err(); err != nil {
				return rep, err
			}
			if err := l.begin(); err != nil {
				return rep, err
			}
			inTx = 0
		}
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	return rep, l.commit()
}

// searchTables are the search tables each dataset feeds while it loads.
var searchTables = map[string][]string{
	"title.basics": {"title_stage"},
	"title.akas":   {"title_stage"},
	"name.basics":  {"name_search"},
}

func jsonList(s string) any {
	if s == tsv.Null || s == "" {
		return nil
	}
	return s // stored verbatim: comma-separated
}

func boolInt(s string) any {
	switch s {
	case "1":
		return int64(1)
	case "0":
		return int64(0)
	}
	return nil
}

// converter keeps the little state needed to drop duplicate search text: the
// files are sorted by id, so only the current title's folded titles are kept.
type converter struct {
	akaID   int64
	akaSeen map[string]struct{}
}

func emit(c *chunk, table string, vals ...any) {
	c.recs = append(c.recs, rec{table: table, vals: vals})
}

// convert maps one record to rows; it reports false for a malformed id.
func (cv *converter) convert(c *chunk, file string, f []string) bool {
	switch file {
	case "title.basics":
		id, ok := tsv.ID(f[0], "tt")
		if !ok {
			return false
		}
		emit(c, "titles", id, tsv.Str(f[1]), tsv.Str(f[2]), tsv.Str(f[3]), boolInt(f[4]),
			tsv.Int(f[5]), tsv.Int(f[6]), tsv.Int(f[7]), jsonList(f[8]))
		p := foldField(f[2])
		if p != "" {
			emit(c, "title_stage", id, p)
		}
		if o := foldField(f[3]); o != "" && o != p {
			emit(c, "title_stage", id, o)
		}
	case "title.akas":
		id, ok := tsv.ID(f[0], "tt")
		if !ok {
			return false
		}
		// types/attributes are arrays; accept \x02 as a separator too and store
		// them comma-separated like every other list field.
		emit(c, "akas", id, tsv.Int(f[1]), tsv.Str(f[2]), tsv.Str(f[3]), tsv.Str(f[4]),
			jsonList(strings.ReplaceAll(f[5], "\x02", ",")), jsonList(strings.ReplaceAll(f[6], "\x02", ",")), boolInt(f[7]))
		if id != cv.akaID || cv.akaSeen == nil {
			cv.akaID, cv.akaSeen = id, map[string]struct{}{}
		}
		if t := foldField(f[2]); t != "" {
			if _, dup := cv.akaSeen[t]; !dup {
				cv.akaSeen[t] = struct{}{}
				emit(c, "title_stage", id, t)
			}
		}
	case "title.ratings":
		id, ok := tsv.ID(f[0], "tt")
		if !ok {
			return false
		}
		emit(c, "ratings", id, tsv.Float(f[1]), tsv.Int(f[2]))
	case "title.episode":
		id, ok1 := tsv.ID(f[0], "tt")
		parent, ok2 := tsv.ID(f[1], "tt")
		if !ok1 || !ok2 {
			return false
		}
		emit(c, "episodes", id, parent, tsv.Int(f[2]), tsv.Int(f[3]))
	case "title.crew":
		id, ok := tsv.ID(f[0], "tt")
		if !ok {
			return false
		}
		for col, role := range []string{"director", "writer"} {
			for i, p := range tsv.List(f[1+col]) {
				if pid, ok := tsv.ID(p, "nm"); ok {
					emit(c, "crew", id, role, int64(i), pid)
				}
			}
		}
	case "title.principals":
		id, ok1 := tsv.ID(f[0], "tt")
		pid, ok2 := tsv.ID(f[2], "nm")
		if !ok1 || !ok2 {
			return false
		}
		emit(c, "principals", id, tsv.Int(f[1]), pid, tsv.Str(f[3]), tsv.Str(f[4]), tsv.Str(f[5]))
	case "name.basics":
		id, ok := tsv.ID(f[0], "nm")
		if !ok {
			return false
		}
		emit(c, "names", id, tsv.Str(f[1]), tsv.Int(f[2]), tsv.Int(f[3]), jsonList(f[4]), nil)
		if n := foldField(f[1]); n != "" {
			emit(c, "name_search", n, id)
		}
		for i, t := range tsv.List(f[5]) {
			if tid, ok := tsv.ID(t, "tt"); ok {
				emit(c, "known_for", id, int64(i), tid)
			}
		}
	default:
		return false
	}
	return true
}

func foldField(s string) string {
	if s == tsv.Null {
		return ""
	}
	return normalize.Fold(s)
}

// FormatID renders a numeric id with its prefix, zero-padded to 7 digits as IMDb does.
func FormatID(prefix string, n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) < 7 {
		s = strings.Repeat("0", 7-len(s)) + s
	}
	return prefix + s
}
