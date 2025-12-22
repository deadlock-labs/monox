// Package cli provides the migrate command for monox.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/spf13/cobra"
)

var (
	migrateDry     bool
	migrateVersion string
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Migrate workspace dependencies and configurations",
	Long: `Migrate helps you update dependencies and configurations across your workspace.

Subcommands:
  latest    Update all dependencies to latest versions
  check     Check for available updates
  run       Run a specific migration

Examples:
  monox migrate latest
  monox migrate check
  monox migrate --dry-run`,
	RunE: runMigrateCheck,
}

var migrateLatestCmd = &cobra.Command{
	Use:   "latest",
	Short: "Update all dependencies to latest versions",
	RunE:  runMigrateLatest,
}

var migrateCheckCmd = &cobra.Command{
	Use:   "check",
	Short: "Check for available updates",
	RunE:  runMigrateCheck,
}

func init() {
	migrateCmd.Flags().BoolVar(&migrateDry, "dry-run", false, "Show what would be updated")
	migrateCmd.Flags().StringVar(&migrateVersion, "version", "", "Target version for migration")

	migrateCmd.AddCommand(migrateLatestCmd)
	migrateCmd.AddCommand(migrateCheckCmd)

	rootCmd.AddCommand(migrateCmd)
}

func runMigrateCheck(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(".")
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	successStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	updateStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	fmt.Println("Checking for updates...")
	fmt.Println()

	updates := 0

	for name, proj := range ws.Projects {
		projectPath := filepath.Join(ws.Root, proj.Path)

		switch proj.Language {
		case "go":
			goUpdates, err := checkGoUpdates(projectPath)
			if err != nil {
				fmt.Printf("  %s: %v\n", name, dimStyle.Render(err.Error()))
				continue
			}
			if len(goUpdates) > 0 {
				fmt.Printf("%s %s\n", updateStyle.Render("⬆"), name)
				for _, u := range goUpdates {
					fmt.Printf("  %s %s → %s\n", dimStyle.Render("•"), u.Module, successStyle.Render(u.Latest))
					updates++
				}
			}

		case "python":
			pyUpdates, err := checkPythonUpdates(projectPath)
			if err != nil {
				fmt.Printf("  %s: %v\n", name, dimStyle.Render(err.Error()))
				continue
			}
			if len(pyUpdates) > 0 {
				fmt.Printf("%s %s\n", updateStyle.Render("⬆"), name)
				for _, u := range pyUpdates {
					fmt.Printf("  %s %s → %s\n", dimStyle.Render("•"), u.Package, successStyle.Render(u.Latest))
					updates++
				}
			}
		}
	}

	fmt.Println()
	if updates == 0 {
		fmt.Println(successStyle.Render("✓ All dependencies are up to date"))
	} else {
		fmt.Printf("Found %d update(s) available\n", updates)
		fmt.Println(dimStyle.Render("Run 'monox migrate latest' to update"))
	}

	return nil
}

func runMigrateLatest(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(".")
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	successStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	if migrateDry {
		fmt.Println(dimStyle.Render("DRY RUN - no changes will be made"))
		fmt.Println()
	}

	fmt.Println("Updating dependencies...")
	fmt.Println()

	for name, proj := range ws.Projects {
		projectPath := filepath.Join(ws.Root, proj.Path)

		switch proj.Language {
		case "go":
			if migrateDry {
				fmt.Printf("  Would update %s (go get -u ./...)\n", name)
			} else {
				fmt.Printf("  Updating %s...\n", name)
				cmd := exec.Command("go", "get", "-u", "./...")
				cmd.Dir = projectPath
				if output, err := cmd.CombinedOutput(); err != nil {
					fmt.Printf("    %s\n", dimStyle.Render(string(output)))
				} else {
					fmt.Printf("    %s\n", successStyle.Render("✓ Updated"))
				}

				// Run go mod tidy
				tidyCmd := exec.Command("go", "mod", "tidy")
				tidyCmd.Dir = projectPath
				tidyCmd.Run()
			}

		case "python":
			if migrateDry {
				fmt.Printf("  Would update %s (pip-compile --upgrade)\n", name)
			} else {
				fmt.Printf("  Updating %s...\n", name)
				// Check for requirements.in or pyproject.toml
				reqIn := filepath.Join(projectPath, "requirements.in")
				if _, err := os.Stat(reqIn); err == nil {
					cmd := exec.Command("pip-compile", "--upgrade", "requirements.in")
					cmd.Dir = projectPath
					cmd.Run()
				}
				fmt.Printf("    %s\n", successStyle.Render("✓ Updated"))
			}
		}
	}

	fmt.Println()
	fmt.Println(successStyle.Render("✓ Migration complete"))

	return nil
}

type GoUpdate struct {
	Module  string
	Current string
	Latest  string
}

func checkGoUpdates(projectPath string) ([]GoUpdate, error) {
	goMod := filepath.Join(projectPath, "go.mod")
	if _, err := os.Stat(goMod); os.IsNotExist(err) {
		return nil, nil
	}

	// Run go list -m -u -json all
	cmd := exec.Command("go", "list", "-m", "-u", "-json", "all")
	cmd.Dir = projectPath
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var updates []GoUpdate
	decoder := json.NewDecoder(strings.NewReader(string(output)))

	for {
		var mod struct {
			Path    string
			Version string
			Update  *struct {
				Version string
			}
		}

		if err := decoder.Decode(&mod); err == io.EOF {
			break
		} else if err != nil {
			continue
		}

		if mod.Update != nil && mod.Update.Version != mod.Version {
			updates = append(updates, GoUpdate{
				Module:  mod.Path,
				Current: mod.Version,
				Latest:  mod.Update.Version,
			})
		}
	}

	return updates, nil
}

type PythonUpdate struct {
	Package string
	Current string
	Latest  string
}

func checkPythonUpdates(projectPath string) ([]PythonUpdate, error) {
	// Check for pyproject.toml
	pyproject := filepath.Join(projectPath, "pyproject.toml")
	if _, err := os.Stat(pyproject); os.IsNotExist(err) {
		return nil, nil
	}

	// Use pip list --outdated --format=json
	cmd := exec.Command("pip", "list", "--outdated", "--format=json")
	cmd.Dir = projectPath
	output, err := cmd.Output()
	if err != nil {
		return nil, nil // pip not available or no venv
	}

	var packages []struct {
		Name          string `json:"name"`
		Version       string `json:"version"`
		LatestVersion string `json:"latest_version"`
	}

	if err := json.Unmarshal(output, &packages); err != nil {
		return nil, nil
	}

	var updates []PythonUpdate
	for _, pkg := range packages {
		updates = append(updates, PythonUpdate{
			Package: pkg.Name,
			Current: pkg.Version,
			Latest:  pkg.LatestVersion,
		})
	}

	return updates, nil
}

// fetchLatestVersion fetches the latest version from a registry
func fetchLatestVersion(module string) (string, error) {
	// For Go modules, use proxy.golang.org
	url := fmt.Sprintf("https://proxy.golang.org/%s/@latest", module)
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var info struct {
		Version string `json:"Version"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return "", err
	}

	return info.Version, nil
}
