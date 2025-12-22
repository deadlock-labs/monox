// Package cli provides the watch command for monox.
package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/fsnotify/fsnotify"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/spf13/cobra"
)

var (
	watchProjects []string
	watchDebounce int
)

var watchCmd = &cobra.Command{
	Use:   "watch <task> [tasks...]",
	Short: "Watch for changes and run tasks automatically",
	Long: `Watch for file changes and automatically run tasks when files change.

This is useful for development workflows where you want to continuously
run build, test, or lint tasks as you make changes.

Examples:
  monox watch build
  monox watch test --projects=api
  monox watch build test --debounce=500`,
	Args: cobra.MinimumNArgs(1),
	RunE: runWatch,
}

func init() {
	watchCmd.Flags().StringSliceVarP(&watchProjects, "projects", "p", nil, "Watch only specified projects")
	watchCmd.Flags().IntVar(&watchDebounce, "debounce", 300, "Debounce time in milliseconds")

	rootCmd.AddCommand(watchCmd)
}

func runWatch(cmd *cobra.Command, args []string) error {
	tasks := args

	ws, err := workspace.Discover(".")
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	// Filter projects if specified
	projects := make(map[string]string) // name -> path
	for name, proj := range ws.Projects {
		if len(watchProjects) > 0 {
			found := false
			for _, p := range watchProjects {
				if p == name {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		projects[name] = filepath.Join(ws.Root, proj.Path)
	}

	if len(projects) == 0 {
		return fmt.Errorf("no projects to watch")
	}

	// Create watcher
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("failed to create watcher: %w", err)
	}
	defer watcher.Close()

	// Add project directories to watcher
	for name, path := range projects {
		if err := addDirRecursive(watcher, path); err != nil {
			return fmt.Errorf("failed to watch %s: %w", name, err)
		}
	}

	successStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	fmt.Println(successStyle.Render("👀 Watching for changes..."))
	fmt.Printf("   Projects: %s\n", strings.Join(keysString(projects), ", "))
	fmt.Printf("   Tasks: %s\n", strings.Join(tasks, ", "))
	fmt.Println(dimStyle.Render("   Press Ctrl+C to stop"))
	fmt.Println()

	// Handle signals
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Debounce timer
	var debounceTimer *time.Timer
	debounceDelay := time.Duration(watchDebounce) * time.Millisecond

	// Track which projects changed
	changedProjects := make(map[string]bool)

	runTasks := func() {
		if len(changedProjects) == 0 {
			return
		}

		projectList := keys(changedProjects)
		changedProjects = make(map[string]bool)

		fmt.Println()
		fmt.Printf("%s Changes detected in: %s\n",
			dimStyle.Render(time.Now().Format("15:04:05")),
			strings.Join(projectList, ", "))

		// Build command args
		cmdArgs := append([]string{"run"}, tasks...)
		cmdArgs = append(cmdArgs, "--projects="+strings.Join(projectList, ","))

		// Run monox
		runCmd.SetArgs(append(tasks, "--projects="+strings.Join(projectList, ",")))
		if err := runCmd.Execute(); err != nil {
			fmt.Printf("Task failed: %v\n", err)
		}

		fmt.Println()
		fmt.Println(dimStyle.Render("Watching for changes..."))
	}

	for {
		select {
		case <-sigChan:
			fmt.Println("\n" + dimStyle.Render("Stopped watching"))
			return nil

		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}

			// Skip non-write events
			if !event.Has(fsnotify.Write) && !event.Has(fsnotify.Create) {
				continue
			}

			// Skip hidden files and common non-source files
			base := filepath.Base(event.Name)
			if strings.HasPrefix(base, ".") || strings.HasSuffix(base, "~") {
				continue
			}

			// Find which project this file belongs to
			for name, path := range projects {
				if strings.HasPrefix(event.Name, path) {
					changedProjects[name] = true
					break
				}
			}

			// Reset debounce timer
			if debounceTimer != nil {
				debounceTimer.Stop()
			}
			debounceTimer = time.AfterFunc(debounceDelay, runTasks)

		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			fmt.Printf("Watcher error: %v\n", err)

		case <-ctx.Done():
			return nil
		}
	}
}

func addDirRecursive(watcher *fsnotify.Watcher, path string) error {
	return filepath.Walk(path, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip hidden directories and common non-source directories
		if info.IsDir() {
			base := filepath.Base(p)
			if strings.HasPrefix(base, ".") ||
				base == "node_modules" ||
				base == "vendor" ||
				base == "__pycache__" ||
				base == "dist" ||
				base == "build" {
				return filepath.SkipDir
			}
			return watcher.Add(p)
		}
		return nil
	})
}

func keys(m map[string]bool) []string {
	result := make([]string, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	return result
}

func keysString(m map[string]string) []string {
	result := make([]string, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	return result
}
