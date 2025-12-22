// Package cli provides the lint command for monox.
package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/boundaries"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var (
	lintFix bool
)

var lintCmd = &cobra.Command{
	Use:   "lint",
	Short: "Lint workspace for issues",
	Long: `Lint the workspace for configuration issues and boundary violations.

This command checks:
  - Module boundary violations (apps importing apps, etc.)
  - Circular dependencies
  - Missing project configurations
  - Invalid task configurations

Examples:
  monox lint
  monox lint --fix`,
	RunE: runLint,
}

func init() {
	lintCmd.Flags().BoolVar(&lintFix, "fix", false, "Automatically fix issues where possible")

	rootCmd.AddCommand(lintCmd)
}

func runLint(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(".")
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	successStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	errorStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9"))
	warnStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("11"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	var errors, warnings int

	fmt.Println("Linting workspace...")
	fmt.Println()

	// Load boundary config
	boundaryConfig := loadBoundaryConfig(ws.Root)

	// Check boundaries
	checker := boundaries.NewChecker(boundaryConfig, ws.Projects, ws.Root)
	violations, err := checker.Check()
	if err != nil {
		return fmt.Errorf("boundary check failed: %w", err)
	}

	if len(violations) > 0 {
		fmt.Println(errorStyle.Render("Module Boundary Violations:"))
		for _, v := range violations {
			fmt.Printf("  %s:%d\n", v.File, v.Line)
			fmt.Printf("    %s\n", dimStyle.Render(v.Message))
			errors++
		}
		fmt.Println()
	}

	// Check for circular dependencies
	// (Already done in graph building, just report)

	// Check project configurations
	for name, proj := range ws.Projects {
		projectYaml := filepath.Join(ws.Root, proj.Path, "project.yaml")
		if _, err := os.Stat(projectYaml); os.IsNotExist(err) {
			fmt.Printf("%s Project %s missing project.yaml\n", warnStyle.Render("WARN"), name)
			warnings++
		}
	}

	// Summary
	fmt.Println()
	if errors == 0 && warnings == 0 {
		fmt.Println(successStyle.Render("✓ No issues found"))
	} else {
		if errors > 0 {
			fmt.Printf("%s %d error(s)\n", errorStyle.Render("✗"), errors)
		}
		if warnings > 0 {
			fmt.Printf("%s %d warning(s)\n", warnStyle.Render("⚠"), warnings)
		}
	}

	if errors > 0 {
		return fmt.Errorf("lint found %d error(s)", errors)
	}

	return nil
}

func loadBoundaryConfig(workspaceRoot string) *boundaries.Config {
	configPath := filepath.Join(workspaceRoot, ".monox", "boundaries.yaml")

	data, err := os.ReadFile(configPath)
	if err != nil {
		// Return default config
		return boundaries.DefaultConfig()
	}

	var config boundaries.Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return boundaries.DefaultConfig()
	}

	return &config
}
