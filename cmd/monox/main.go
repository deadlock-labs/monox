// Package main is the entry point for the monox CLI.
// monox is a blazing-fast, polyglot monorepo management tool written in Go.
// It provides dependency graph analysis, smart affected detection, caching,
// and parallel task execution with first-class support for multiple languages.
package main

import (
	"os"

	"github.com/deadlock-labs/monox/internal/cli"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Version information - set via ldflags during build
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	// Configure zerolog for pretty console output
	log.Logger = zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr}).
		With().
		Timestamp().
		Logger()

	// Create and execute the root command
	rootCmd := cli.NewRootCommand(version, commit, date)
	if err := rootCmd.Execute(); err != nil {
		log.Fatal().Err(err).Msg("Command failed")
	}
}
