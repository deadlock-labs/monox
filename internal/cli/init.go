// Package cli provides the init command for monox.
package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/config"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/spf13/cobra"
)

var (
	initName   string
	initPreset string
)

var initCmd = &cobra.Command{
	Use:   "init [path]",
	Short: "Initialize a new monox workspace",
	Long: `Initialize a new monox workspace by creating a monox.yaml configuration file.

If no path is specified, the current directory is used.

Presets:
  go       - Go monorepo with apps/ and libs/ directories
  python   - Python monorepo with apps/ and libs/ directories
  mixed    - Polyglot monorepo supporting Go and Python

Examples:
  monox init
  monox init ./my-monorepo
  monox init --name my-project --preset go`,
	Args: cobra.MaximumNArgs(1),
	RunE: runInit,
}

func init() {
	initCmd.Flags().StringVar(&initName, "name", "", "Name of the workspace")
	initCmd.Flags().StringVar(&initPreset, "preset", "", "Workspace preset (go, python, mixed)")
}

func runInit(cmd *cobra.Command, args []string) error {
	path := "."
	if len(args) > 0 {
		path = args[0]
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("failed to resolve path: %w", err)
	}

	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		if err := os.MkdirAll(absPath, 0755); err != nil {
			return fmt.Errorf("failed to create directory: %w", err)
		}
	}

	configPath := filepath.Join(absPath, "monox.yaml")
	if _, err := os.Stat(configPath); err == nil {
		return fmt.Errorf("monox.yaml already exists in %s", absPath)
	}

	name := initName
	if name == "" {
		name = filepath.Base(absPath)
	}

	cfg := createWorkspaceConfig(name, initPreset)

	if err := config.Save(absPath, cfg); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	if err := createDirectoryStructure(absPath, initPreset); err != nil {
		return fmt.Errorf("failed to create directories: %w", err)
	}

	if err := createPresetFiles(absPath, name, initPreset); err != nil {
		return fmt.Errorf("failed to create preset files: %w", err)
	}

	successStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	pathStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("12"))

	fmt.Println(successStyle.Render("✓ Initialized monox workspace"))
	fmt.Println()
	fmt.Println("  Created " + pathStyle.Render(configPath))
	fmt.Println()
	fmt.Println("Next steps:")
	if initPreset == "go" || initPreset == "mixed" {
		fmt.Println("  1. Run " + pathStyle.Render("monox generate go:app myapp") + " to create a Go app")
		fmt.Println("  2. Run " + pathStyle.Render("monox generate go:lib mylib") + " to create a Go library")
	}
	if initPreset == "python" || initPreset == "mixed" {
		fmt.Println("  1. Run " + pathStyle.Render("monox generate python:app myapp") + " to create a Python app")
		fmt.Println("  2. Run " + pathStyle.Render("monox generate python:lib mylib") + " to create a Python library")
	}
	if initPreset == "" {
		fmt.Println("  1. Add projects or use " + pathStyle.Render("monox generate go:app myapp"))
	}
	fmt.Println("  3. Run " + pathStyle.Render("monox list") + " to see discovered projects")
	fmt.Println("  4. Run " + pathStyle.Render("monox run build") + " to build all projects")

	return nil
}

func createWorkspaceConfig(name, preset string) *api.WorkspaceConfig {
	cfg := &api.WorkspaceConfig{
		Version: 1,
		Name:    name,
		Cache: api.CacheConfig{
			Enabled: true,
			Local: api.LocalCacheConfig{
				Enabled: true,
				Path:    ".monox/cache",
			},
		},
		Discovery: api.DiscoveryConfig{
			Include: []string{"apps/*", "libs/*", "packages/*"},
			Exclude: []string{"node_modules", ".git", "vendor", "__pycache__", ".venv", "venv", "dist", "build"},
		},
		TargetDefaults: make(map[string]api.Task),
		Tasks:          make(map[string]api.Task),
		TaskPipeline: map[string]api.TaskPipelineConfig{
			"build": {DependsOn: []string{"^build"}, Cache: true},
			"test":  {DependsOn: []string{"build"}, Cache: true},
			"lint":  {Cache: true},
		},
	}

	switch preset {
	case "go":
		cfg.TargetDefaults["build"] = api.Task{Command: "go", Args: []string{"build", "./..."}, DependsOn: []string{"^build"}, Cache: true}
		cfg.TargetDefaults["test"] = api.Task{Command: "go", Args: []string{"test", "./..."}, DependsOn: []string{"build"}, Cache: true}
		cfg.TargetDefaults["lint"] = api.Task{Command: "go", Args: []string{"vet", "./..."}, Cache: true}
	case "python":
		cfg.TargetDefaults["build"] = api.Task{Command: "python", Args: []string{"-m", "build"}, DependsOn: []string{"^build"}, Cache: true}
		cfg.TargetDefaults["test"] = api.Task{Command: "pytest", Args: []string{"-v"}, DependsOn: []string{"install"}, Cache: true}
		cfg.TargetDefaults["lint"] = api.Task{Command: "ruff", Args: []string{"check", "."}, Cache: true}
		cfg.TargetDefaults["install"] = api.Task{Command: "pip", Args: []string{"install", "-e", ".[dev]"}, Cache: false}
	case "mixed":
		cfg.TargetDefaults["build"] = api.Task{DependsOn: []string{"^build"}, Cache: true}
		cfg.TargetDefaults["test"] = api.Task{DependsOn: []string{"build"}, Cache: true}
	}

	return cfg
}

func createDirectoryStructure(absPath, preset string) error {
	dirs := []string{"apps", "libs"}
	for _, dir := range dirs {
		dirPath := filepath.Join(absPath, dir)
		if err := os.MkdirAll(dirPath, 0755); err != nil {
			return err
		}
		gitkeep := filepath.Join(dirPath, ".gitkeep")
		if err := os.WriteFile(gitkeep, []byte(""), 0644); err != nil {
			return err
		}
	}
	return nil
}

func createPresetFiles(absPath, name, preset string) error {
	gitignore := `# Build outputs
dist/
build/
*.exe
*.dll
*.so
*.dylib

# Dependencies
node_modules/
vendor/
__pycache__/
*.pyc
.venv/
venv/

# IDE
.idea/
.vscode/
*.swp

# Monox
.monox/

# OS
.DS_Store
Thumbs.db
`
	if err := os.WriteFile(filepath.Join(absPath, ".gitignore"), []byte(gitignore), 0644); err != nil {
		return err
	}

	readme := fmt.Sprintf(`# %s

A monorepo managed by [monox](https://github.com/deadlock-labs/monox).

## Structure

%s
%s/
├── apps/           # Applications
├── libs/           # Shared libraries
├── monox.yaml      # Workspace configuration
└── README.md
%s

## Commands

%sbash
# List all projects
monox list

# Run build for all projects
monox run build

# Run tests
monox run test

# Generate a new project
monox generate go:app myapp
monox generate go:lib mylib
monox generate python:app myapp
monox generate python:lib mylib
%s
`, name, "```", name, "```", "```", "```")
	if err := os.WriteFile(filepath.Join(absPath, "README.md"), []byte(readme), 0644); err != nil {
		return err
	}

	if preset == "go" || preset == "mixed" {
		gowork := `go 1.22

use (
	// Add Go modules here
	// ./apps/myapp
	// ./libs/mylib
)
`
		if err := os.WriteFile(filepath.Join(absPath, "go.work"), []byte(gowork), 0644); err != nil {
			return err
		}
	}

	return nil
}
