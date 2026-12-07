// Command cinego downloads IMDb's non-commercial datasets, imports them into
// SQLite, and answers lookups and searches from the CLI or a read-only HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := newRoot().ExecuteContext(ctx)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(commandExitCode(err))
	}
}

// Live protocol errors preserve their status after writing a JSON envelope.
// Existing dataset errors continue to use exit status 1.
func commandExitCode(err error) int {
	if err == nil {
		return 0
	}
	var status interface{ ExitCode() int }
	if errors.As(err, &status) {
		return status.ExitCode()
	}
	return 1
}
