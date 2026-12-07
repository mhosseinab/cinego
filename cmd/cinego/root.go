package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mhosseinab/cinego/internal/download"
	"github.com/mhosseinab/cinego/internal/server"
	"github.com/mhosseinab/cinego/internal/store"
)

type opts struct {
	db, dir, logFormat, logLevel, baseURL string
	memoryLimit                           string
	cacheMiB                              int
	log                                   *slog.Logger
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func newRoot() *cobra.Command {
	o := &opts{}
	root := &cobra.Command{
		Use:     "cinego",
		Short:   "Query IMDb datasets locally or use the optional live mobile API",
		Version: buildVersion(),
		Long: "cinego downloads IMDb's dataset files, imports them into a local SQLite database,\n" +
			"and looks up and searches titles and people from the CLI or a read-only HTTP API.\n" +
			"The explicit `live` commands query IMDb's unofficial mobile API without a database.\n\n" +
			"DATA LICENCE: " + store.License,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			var lvl slog.Level
			if err := lvl.UnmarshalText([]byte(o.logLevel)); err != nil {
				return err
			}
			if o.memoryLimit != "" {
				n, err := parseBytes(o.memoryLimit)
				if err != nil {
					return fmt.Errorf("--memory-limit: %w", err)
				}
				debug.SetMemoryLimit(n)
			}
			hopts := &slog.HandlerOptions{Level: lvl}
			w := cmd.ErrOrStderr()
			switch o.logFormat {
			case "json":
				o.log = slog.New(slog.NewJSONHandler(w, hopts))
			case "text":
				o.log = slog.New(slog.NewTextHandler(w, hopts))
			default:
				return fmt.Errorf("--log-format must be json or text")
			}
			return nil
		},
	}
	root.SetHelpTemplate(root.HelpTemplate() + "\n" + store.License + "\n")
	pf := root.PersistentFlags()
	pf.StringVar(&o.db, "db", envOr("CINEGO_DB", "sqlite://imdb.db"), "database URI: sqlite:///path.db (env CINEGO_DB)")
	pf.StringVar(&o.logFormat, "log-format", "text", "log format: text or json")
	pf.StringVar(&o.logLevel, "log-level", "info", "log level: debug, info, warn, error")
	pf.StringVar(&o.memoryLimit, "memory-limit", "", "soft limit for Go's heap, e.g. 1GiB or 1536MiB (like GOMEMLIMIT; excludes --sqlite-cache)")

	root.AddCommand(downloadCmd(o), importCmd(o), refreshCmd(o), getCmd(o), searchCmd(o), serveCmd(o), liveCmd())
	return root
}

func addDir(cmd *cobra.Command, o *opts) {
	cmd.Flags().StringVar(&o.dir, "dir", envOr("CINEGO_DIR", "data"), "dataset directory (env CINEGO_DIR)")
}

func addCache(cmd *cobra.Command, o *opts) {
	cmd.Flags().IntVar(&o.cacheMiB, "sqlite-cache", store.DefaultCacheMiB,
		"SQLite page cache for the import, in MiB (outside Go's heap and --memory-limit)")
}

func addBaseURL(cmd *cobra.Command, o *opts) {
	cmd.Flags().StringVar(&o.baseURL, "base-url", download.DefaultBaseURL, "dataset base URL")
	_ = cmd.Flags().MarkHidden("base-url")
}

func runDownload(ctx context.Context, o *opts, only []string, out io.Writer) (changed int, err error) {
	sel, err := store.Select(only)
	if err != nil {
		return 0, err
	}
	c := &download.Client{BaseURL: o.baseURL, Dir: o.dir, HTTP: download.NewHTTPClient(), Logger: o.log}
	for _, d := range sel {
		r, err := c.Fetch(ctx, d.FileName())
		if err != nil {
			return changed, err
		}
		if r.Changed {
			changed++
		}
		state := "unchanged"
		if r.Changed {
			state = "downloaded"
		}
		_, _ = fmt.Fprintf(out, "%-26s %s\n", d.FileName(), state)
	}
	return changed, nil
}

func downloadCmd(o *opts) *cobra.Command {
	var only []string
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Download dataset files, skipping unchanged ones and resuming partial ones",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := runDownload(cmd.Context(), o, only, cmd.OutOrStdout())
			return err
		},
	}
	addDir(cmd, o)
	addBaseURL(cmd, o)
	cmd.Flags().StringSliceVar(&only, "only", nil, "datasets: basics,akas,ratings,episode,crew,principals,names")
	return cmd
}

func runImport(ctx context.Context, o *opts, only []string, out io.Writer) error {
	if o.cacheMiB < 1 {
		return fmt.Errorf("--sqlite-cache must be at least 1 (MiB)")
	}
	path, err := store.PathFromURI(o.db)
	if err != nil {
		return err
	}
	start := time.Now()
	reps, err := store.Import(ctx, store.ImportOptions{Dir: o.dir, DBPath: path, Only: only, Logger: o.log, CacheMiB: o.cacheMiB})
	if err != nil {
		return err
	}
	for _, r := range reps {
		note := ""
		if r.Copied {
			note = " (kept from previous database)"
		}
		_, _ = fmt.Fprintf(out, "%-18s %12d rows%s\n", r.File, r.Rows, note)
	}
	_, _ = fmt.Fprintf(out, "imported into %s in %s\n", path, time.Since(start).Round(time.Second))
	return nil
}

func importCmd(o *opts) *cobra.Command {
	var only []string
	cmd := &cobra.Command{
		Use:   "import",
		Short: "Import dataset files into a fresh database and swap it in atomically",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runImport(cmd.Context(), o, only, cmd.OutOrStdout())
		},
	}
	addDir(cmd, o)
	addCache(cmd, o)
	cmd.Flags().StringSliceVar(&only, "only", nil, "datasets to re-import; others are kept from the existing database")
	return cmd
}

func refreshCmd(o *opts) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "refresh",
		Short: "Download, import and swap in one step (for daily cron)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			changed, err := runDownload(cmd.Context(), o, nil, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			path, err := store.PathFromURI(o.db)
			if err != nil {
				return err
			}
			if _, statErr := os.Stat(path); changed == 0 && statErr == nil && !force {
				o.log.Info("no dataset changed; database left as is", "db", path)
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "no dataset changed; import skipped")
				return nil
			}
			return runImport(cmd.Context(), o, nil, cmd.OutOrStdout())
		},
	}
	addDir(cmd, o)
	addCache(cmd, o)
	addBaseURL(cmd, o)
	cmd.Flags().BoolVar(&force, "force", false, "import even if no file changed")
	return cmd
}

func openDB(o *opts) (*store.DB, error) {
	path, err := store.PathFromURI(o.db)
	if err != nil {
		return nil, err
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w (run `cinego import` first)", path, err)
	}
	return db, nil
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func checkFormat(f string) error {
	if f != "json" && f != "text" {
		return fmt.Errorf("--format must be json or text")
	}
	return nil
}

func getCmd(o *opts) *cobra.Command {
	cmd := &cobra.Command{Use: "get", Short: "Look up a title or a person by IMDb id"}
	var format string
	title := &cobra.Command{
		Use:   "title TCONST",
		Short: "Show a title, e.g. tt0133093",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkFormat(format); err != nil {
				return err
			}
			db, err := openDB(o)
			if err != nil {
				return err
			}
			defer func() { _ = db.Close() }()
			t, err := db.GetTitle(cmd.Context(), args[0])
			if errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("title %s not found", args[0])
			}
			if err != nil {
				return err
			}
			if format == "json" {
				return printJSON(cmd.OutOrStdout(), t)
			}
			return textTitle(cmd.OutOrStdout(), t)
		},
	}
	name := &cobra.Command{
		Use:   "name NCONST",
		Short: "Show a person, e.g. nm0000206",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkFormat(format); err != nil {
				return err
			}
			db, err := openDB(o)
			if err != nil {
				return err
			}
			defer func() { _ = db.Close() }()
			n, err := db.GetName(cmd.Context(), args[0])
			if errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("name %s not found", args[0])
			}
			if err != nil {
				return err
			}
			if format == "json" {
				return printJSON(cmd.OutOrStdout(), n)
			}
			return textName(cmd.OutOrStdout(), n)
		},
	}
	for _, c := range []*cobra.Command{title, name} {
		c.Flags().StringVar(&format, "format", "text", "output format: json or text")
		cmd.AddCommand(c)
	}
	return cmd
}

func searchCmd(o *opts) *cobra.Command {
	cmd := &cobra.Command{Use: "search", Short: "Search titles or people"}
	var format, kind string
	var year, limit int
	title := &cobra.Command{
		Use:   "title QUERY",
		Short: "Search primary, original and alternate titles",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkFormat(format); err != nil {
				return err
			}
			db, err := openDB(o)
			if err != nil {
				return err
			}
			defer func() { _ = db.Close() }()
			hits, err := db.SearchTitles(cmd.Context(), store.TitleQuery{Q: strings.Join(args, " "), Kind: kind, Year: year, Limit: limit})
			if err != nil {
				return err
			}
			if format == "json" {
				return printJSON(cmd.OutOrStdout(), hits)
			}
			return textTitleHits(cmd.OutOrStdout(), hits)
		},
	}
	title.Flags().StringVar(&kind, "kind", "", "title type: movie, tvSeries, tvEpisode, short, …")
	title.Flags().IntVar(&year, "year", 0, "start year")
	name := &cobra.Command{
		Use:   "name QUERY",
		Short: "Search people by name",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkFormat(format); err != nil {
				return err
			}
			db, err := openDB(o)
			if err != nil {
				return err
			}
			defer func() { _ = db.Close() }()
			hits, err := db.SearchNames(cmd.Context(), strings.Join(args, " "), limit)
			if err != nil {
				return err
			}
			if format == "json" {
				return printJSON(cmd.OutOrStdout(), hits)
			}
			return textNameHits(cmd.OutOrStdout(), hits)
		},
	}
	for _, c := range []*cobra.Command{title, name} {
		c.Flags().StringVar(&format, "format", "text", "output format: json or text")
		c.Flags().IntVar(&limit, "limit", 10, "maximum results (1-100)")
		cmd.AddCommand(c)
	}
	return cmd
}

func serveCmd(o *opts) *cobra.Command {
	var addr string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the read-only HTTP API",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := store.PathFromURI(o.db)
			if err != nil {
				return err
			}
			live, err := store.OpenLive(path, o.log)
			if err != nil {
				return fmt.Errorf("open %s: %w", path, err)
			}
			defer func() { _ = live.Close() }()
			o.log.Info("data licence", "notice", store.License)
			return server.Run(cmd.Context(), addr, server.Handler(live, o.log), o.log)
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:8080", "listen address")
	return cmd
}
