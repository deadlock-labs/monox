// Package cli provides the generate command for monox.
package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/generators"
	"github.com/spf13/cobra"
)

var (
	genDirectory  string
	genTags       []string
	genDryRun     bool
	genStyle      string
	genRouting    bool
	genTypescript bool
	genStandalone bool
	genAppRouter  bool
	genSrcDir     bool
	genPrefix     string
	genBundler    string
)

var generateCmd = &cobra.Command{
	Use:     "generate <generator> <name>",
	Aliases: []string{"g", "gen"},
	Short:   "Generate code using generators",
	Long: `Generate applications, libraries, and other code artifacts.

Available generators:
  go:app        Generate a Go application
  go:lib        Generate a Go library
  python:app    Generate a Python application
  python:lib    Generate a Python library
  react:app     Generate a React application (Vite + TypeScript)
  react:lib     Generate a React component library
  angular:app   Generate an Angular application (standalone)
  angular:lib   Generate an Angular library
  next:app      Generate a Next.js application (App Router)
  workspace     Generate a new workspace with projects

Examples:
  monox generate go:app myapi
  monox generate go:lib utils --directory=libs
  monox generate react:app dashboard --style=tailwind
  monox generate angular:app admin --routing --style=scss
  monox generate next:app website --style=tailwind
  monox g python:app backend --tags=api,backend
  monox g react:lib ui-components --dry-run`,
	Args: cobra.MinimumNArgs(2),
	RunE: runGenerate,
}

func init() {
	generateCmd.Flags().StringVarP(&genDirectory, "directory", "d", "", "Directory to create the project in (default: apps/ for apps, libs/ for libs)")
	generateCmd.Flags().StringSliceVarP(&genTags, "tags", "t", nil, "Tags to add to the project")
	generateCmd.Flags().BoolVar(&genDryRun, "dry-run", false, "Show what would be generated without creating files")

	// JS Framework options
	generateCmd.Flags().StringVar(&genStyle, "style", "", "Styling: css, scss, tailwind, styled-components, emotion")
	generateCmd.Flags().BoolVar(&genRouting, "routing", false, "Add routing support")
	generateCmd.Flags().BoolVar(&genTypescript, "typescript", true, "Use TypeScript (default: true)")
	generateCmd.Flags().BoolVar(&genStandalone, "standalone", true, "Angular: Use standalone components (default: true)")
	generateCmd.Flags().BoolVar(&genAppRouter, "app-router", true, "Next.js: Use App Router (default: true)")
	generateCmd.Flags().BoolVar(&genSrcDir, "src-dir", false, "Next.js: Use src directory")
	generateCmd.Flags().StringVar(&genPrefix, "prefix", "", "Angular: Component selector prefix")
	generateCmd.Flags().StringVar(&genBundler, "bundler", "vite", "React: Bundler (vite, webpack)")

	rootCmd.AddCommand(generateCmd)
}

func runGenerate(cmd *cobra.Command, args []string) error {
	generatorName := args[0]
	projectName := args[1]

	// Validate project name
	if !isValidProjectName(projectName) {
		return fmt.Errorf("invalid project name %q: must be lowercase alphanumeric with hyphens", projectName)
	}

	// Find workspace root
	workspaceRoot, err := findWorkspaceRoot()
	if err != nil {
		return fmt.Errorf("not in a monox workspace: %w", err)
	}

	// Parse generator
	parts := strings.SplitN(generatorName, ":", 2)
	if len(parts) != 2 {
		return fmt.Errorf("invalid generator format %q: use language:type (e.g., go:app)", generatorName)
	}

	language := parts[0]
	projectType := parts[1]

	// Determine directory
	dir := genDirectory
	if dir == "" {
		switch projectType {
		case "app", "application":
			dir = "apps"
		case "lib", "library":
			dir = "libs"
		default:
			dir = "packages"
		}
	}

	projectPath := filepath.Join(dir, projectName)
	fullPath := filepath.Join(workspaceRoot, projectPath)

	// Check if already exists
	if _, err := os.Stat(fullPath); err == nil {
		return fmt.Errorf("project already exists at %s", projectPath)
	}

	// Create generator config
	config := generators.Config{
		Name:          projectName,
		Path:          projectPath,
		FullPath:      fullPath,
		WorkspaceRoot: workspaceRoot,
		Language:      language,
		ProjectType:   projectType,
		Tags:          genTags,
		DryRun:        genDryRun,
		// JS Framework options
		Style:      genStyle,
		Routing:    genRouting,
		TypeScript: genTypescript,
		Standalone: genStandalone,
		AppRouter:  genAppRouter,
		SrcDir:     genSrcDir,
		Prefix:     genPrefix,
		Bundler:    genBundler,
	}

	// Get the appropriate generator
	gen, err := generators.Get(language, projectType)
	if err != nil {
		return err
	}

	// Show what will be generated
	successStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	pathStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	if genDryRun {
		fmt.Println(dimStyle.Render("DRY RUN - no files will be created"))
		fmt.Println()
	}

	fmt.Printf("Generating %s %s %s at %s\n\n",
		pathStyle.Render(language),
		projectType,
		successStyle.Render(projectName),
		pathStyle.Render(projectPath))

	// Run the generator
	files, err := gen.Generate(config)
	if err != nil {
		return fmt.Errorf("generator failed: %w", err)
	}

	// Show created files
	fmt.Println("Files:")
	for _, f := range files {
		relPath, _ := filepath.Rel(workspaceRoot, f)
		if genDryRun {
			fmt.Printf("  %s %s\n", dimStyle.Render("would create"), pathStyle.Render(relPath))
		} else {
			fmt.Printf("  %s %s\n", successStyle.Render("✓"), pathStyle.Render(relPath))
		}
	}

	if !genDryRun {
		fmt.Println()
		fmt.Println(successStyle.Render("✓ Generated successfully"))
		fmt.Println()
		fmt.Println("Next steps:")
		fmt.Printf("  cd %s\n", projectPath)
		switch language {
		case "go":
			fmt.Println("  go mod tidy")
			fmt.Println("  monox run build --projects=" + projectName)
		case "python", "py":
			fmt.Println("  pip install -e .")
			fmt.Println("  monox run test --projects=" + projectName)
		case "react":
			fmt.Println("  npm install")
			fmt.Println("  monox run dev --projects=" + projectName)
		case "angular", "ng":
			fmt.Println("  npm install")
			fmt.Println("  monox run serve --projects=" + projectName)
		case "next", "nextjs":
			fmt.Println("  npm install")
			fmt.Println("  monox run dev --projects=" + projectName)
		default:
			fmt.Println("  npm install")
			fmt.Println("  monox run build --projects=" + projectName)
		}
	}

	return nil
}

func isValidProjectName(name string) bool {
	if len(name) == 0 {
		return false
	}
	for _, c := range name {
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func findWorkspaceRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		configPath := filepath.Join(dir, "monox.yaml")
		if _, err := os.Stat(configPath); err == nil {
			return dir, nil
		}

		configPath = filepath.Join(dir, "monox.yml")
		if _, err := os.Stat(configPath); err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no monox.yaml found")
		}
		dir = parent
	}
}
