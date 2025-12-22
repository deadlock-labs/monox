// Package cli provides the command-line interface for monox.
package cli

import (
	"os"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	verbose bool
	quiet   bool
)

// rootCmd is the base command for monox.
var rootCmd = &cobra.Command{
	Use:   "monox",
	Short: "A polyglot monorepo build tool",
	Long: `Monox is a fast, extensible monorepo build tool that supports
multiple languages including Go and Python. It provides:

  • Affected project detection using git
  • Parallel task execution with dependency awareness
  • Local and remote caching (S3, GCS)
  • Extensible plugin architecture for language support

Use "monox [command] --help" for more information about a command.`,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		setupLogging()
	},
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute runs the CLI.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Enable verbose output")
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "Suppress non-error output")

	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(affectedCmd)
	rootCmd.AddCommand(graphCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(cacheCmd)
}

func setupLogging() {
	output := zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: "15:04:05"}

	level := zerolog.InfoLevel
	if verbose {
		level = zerolog.DebugLevel
	}
	if quiet {
		level = zerolog.ErrorLevel
	}

	log.Logger = zerolog.New(output).With().Timestamp().Logger().Level(level)
}

// NewRootCommand creates a new root command with version information.
func NewRootCommand(version, commit, date string) *cobra.Command {
	rootCmd.Version = version

	// Set the version template
	rootCmd.SetVersionTemplate(`{{printf "monox %s\n" .Version}}`)

	// Add version flag info
	if commit != "none" {
		rootCmd.Long += "\n\nVersion: " + version + " (" + commit[:min(7, len(commit))] + ") built " + date
	}

	return rootCmd
}

// GetWorkspaceRoot returns the workspace root directory.
func GetWorkspaceRoot() string {
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}
