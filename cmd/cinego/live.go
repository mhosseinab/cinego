// Copyright 2026 IMDbPie Go contributors.
// Adapted for CineGo. SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mhosseinab/cinego/imdbpie"
	"github.com/mhosseinab/cinego/internal/liveapi"
)

// liveCmd keeps network requests explicit: none of these commands open the
// dataset database, and none of the existing dataset commands call IMDb's API.
func liveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "live",
		Short: "Query IMDb's unofficial mobile API without a local dataset",
		Long: "Query IMDb's unofficial mobile JSON API using the embedded IMDbPie client.\n" +
			"Use raw responses or normalized title/person data. No dataset import is required.\n" +
			"IMDb controls this service and may change or deny its endpoints.\n\n" +
			"Examples:\n" +
			"  cinego live search_for_title --query Interstellar\n" +
			"  cinego live get_title --id tt0111161 --format normalized\n" +
			"  cinego live run < request.json\n" +
			"  cinego live serve --addr 127.0.0.1:8081",
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) != 0 {
				return writeLiveInputError(c, "", "unknown live command: "+args[0])
			}
			return c.Help()
		},
	}
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return writeLiveInputError(c, "", err.Error())
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "run",
		Short: "Read one JSON request from stdin and write one JSON result",
		Args:  liveNoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			in, err := liveapi.DecodeInput(c.InOrStdin())
			if err != nil {
				return liveapi.WriteResult(c.OutOrStdout(), liveapi.Failure(in.Operation, err))
			}
			return executeLive(c, in)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "operations",
		Short: "List raw and normalized operations as JSON",
		Args:  liveNoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return liveapi.WriteJSON(c.OutOrStdout(), liveapi.Operations())
		},
	})
	for _, operation := range imdbpie.Operations() {
		cmd.AddCommand(liveOperationCmd(operation))
	}
	cmd.AddCommand(liveServeCmd())
	return cmd
}

func liveNoArgs(cmd *cobra.Command, args []string) error {
	if len(args) != 0 {
		return writeLiveInputError(cmd, "", "unexpected positional arguments; use operation flags or JSON stdin for live run")
	}
	return nil
}

func writeLiveInputError(cmd *cobra.Command, operation, message string) error {
	err := &imdbpie.APIError{Code: "invalid_request", Message: message}
	return liveapi.WriteResult(cmd.OutOrStdout(), liveapi.Failure(operation, err))
}

func executeLive(cmd *cobra.Command, in liveapi.Input) error {
	runner, err := liveapi.FromEnv()
	if err != nil {
		return liveapi.WriteResult(cmd.OutOrStdout(), liveapi.Failure(in.Operation, err))
	}
	return liveapi.WriteResult(cmd.OutOrStdout(), runner.Execute(cmd.Context(), in))
}

func liveOperationCmd(operation string) *cobra.Command {
	in := liveapi.Input{Request: imdbpie.Request{Operation: operation}}
	cmd := &cobra.Command{
		Use:   operation,
		Short: strings.ReplaceAll(operation, "_", " "),
		Args:  liveNoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return executeLive(c, in)
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&in.ID, "id", "", "IMDb title/person ID")
	flags.StringVar(&in.Query, "query", "", "search text")
	flags.IntVar(&in.Season, "season", 0, "season number, starting at 1")
	flags.IntVar(&in.Limit, "limit", 500, "episode API end index (not a result count)")
	flags.IntVar(&in.Offset, "offset", 0, "episode API start index")
	flags.StringVar(&in.Region, "region", "", "two-letter uppercase country code")
	flags.StringVar(&in.Locale, "locale", "", "locale such as en_US or de_AT")
	flags.StringVar(&in.Format, "format", "raw", "response format: raw or normalized")
	flags.BoolVar(&in.ExcludeEpisodes, "exclude-episodes", false, "exclude TV episodes")
	flags.IntVar(&in.TimeoutSeconds, "timeout", 30, "overall request deadline, 1..300 seconds")
	return cmd
}

func liveServeCmd() *cobra.Command {
	var addr string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the live JSON API without opening a dataset database",
		Long: "Serve POST /v1/execute, GET /v1/operations and GET /healthz.\n" +
			"Set CINEGO_IMDB_API_TOKEN for bearer authentication; a token is required\n" +
			"when listening outside loopback. This service is independent of cinego serve.",
		Args: liveNoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			runner, err := liveapi.FromEnv()
			if err != nil {
				return &liveapi.ExitError{Detail: *liveapi.Failure("", err).Error}
			}
			if err := liveapi.Serve(c.Context(), runner, addr, os.Getenv("CINEGO_IMDB_API_TOKEN"), buildVersion(), c.ErrOrStderr()); err != nil {
				return &liveapi.ExitError{Detail: *liveapi.Failure("", fmt.Errorf("live server: %w", err)).Error}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:8081", "listen address")
	return cmd
}
