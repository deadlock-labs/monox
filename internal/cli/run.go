// Package cli provides the run command for monox.
package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/cache"
	"github.com/deadlock-labs/monox/internal/graph"
	"github.com/deadlock-labs/monox/internal/runner"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	_ "github.com/deadlock-labs/monox/internal/plugins/golang"
	_ "github.com/deadlock-labs/monox/internal/plugins/nodejs"
	_ "github.com/deadlock-labs/monox/internal/plugins/python"
)

var (
	runProjects    []string
	runParallel    int
	runDryRun      bool
	runNoCache     bool
	runFailFast    bool
	runOutputStyle string
)

var runCmd = &cobra.Command{
	Use:   "run <task> [tasks...]",
	Short: "Run tasks across projects",
	Long: `Run one or more tasks across all or selected projects in the workspace.

Tasks are executed in dependency order with parallel execution where possible.
Results are cached to avoid redundant work.

Examples:
  monox run build
  monox run build test
  monox run build --projects=api,web
  monox run test --parallel=8
  monox run lint --no-cache`,
	Args: cobra.MinimumNArgs(1),
	RunE: runRun,
}

func init() {
	runCmd.Flags().StringSliceVarP(&runProjects, "projects", "p", nil, "Run only on specified projects")
	runCmd.Flags().IntVar(&runParallel, "parallel", 4, "Number of parallel tasks")
	runCmd.Flags().BoolVar(&runDryRun, "dry-run", false, "Show what would be executed")
	runCmd.Flags().BoolVar(&runNoCache, "no-cache", false, "Disable caching")
	runCmd.Flags().BoolVar(&runFailFast, "fail-fast", false, "Stop on first failure")
	runCmd.Flags().StringVar(&runOutputStyle, "output", "stream", "Output style: stream, grouped, errors-only")
}

func runRun(cmd *cobra.Command, args []string) error {
	taskNames := args

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\nInterrupted, shutting down...")
		cancel()
	}()

	ws, err := workspace.Discover(GetWorkspaceRoot())
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	log.Debug().Str("root", ws.Root).Int("projects", len(ws.Projects)).Msg("Workspace loaded")

	projectGraph, err := graph.BuildFromWorkspace(ws.Projects)
	if err != nil {
		return fmt.Errorf("failed to build project graph: %w", err)
	}

	projects := ws.ListProjects()
	if len(runProjects) > 0 {
		projects = filterProjectsByName(projects, runProjects)
	}

	if len(projects) == 0 {
		fmt.Println("No projects to run")
		return nil
	}

	taskGraph, err := graph.BuildTaskGraph(projectGraph, taskNames, projects, ws.Config.TaskPipeline)
	if err != nil {
		return fmt.Errorf("failed to build task graph: %w", err)
	}

	if taskGraph.Size() == 0 {
		fmt.Println("No tasks to run")
		return nil
	}

	var localCache cache.Cache
	var hasher *cache.Hasher

	if !runNoCache && ws.Config.Cache.Local.Enabled {
		localCache, err = cache.NewLocalCache(ws.Config.Cache.Local.Path, ws.Root)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to initialize cache")
		}
		hasher = cache.NewHasher(ws.Root, ws.Config.GlobalInputs)
	}

	r := runner.NewRunner(runner.Config{
		WorkspaceRoot: ws.Root,
		Cache:         localCache,
		Hasher:        hasher,
		Parallelism:   runParallel,
		DryRun:        runDryRun,
		Verbose:       verbose,
		FailFast:      runFailFast,
	})

	startTime := time.Now()

	titleStyle := lipgloss.NewStyle().Bold(true)
	fmt.Println(titleStyle.Render(fmt.Sprintf("Running %d task(s) on %d project(s)...", taskGraph.Size(), len(projects))))
	fmt.Println()

	go printProgress(r.Events(), runOutputStyle)

	err = r.Run(ctx, taskGraph)

	duration := time.Since(startTime)
	stats := taskGraph.GetStats()

	fmt.Println()
	printSummary(stats, duration, err)

	if err != nil {
		return err
	}

	return nil
}

func filterProjectsByName(projects []*api.Project, names []string) []*api.Project {
	nameSet := make(map[string]bool)
	for _, n := range names {
		nameSet[n] = true
	}

	var filtered []*api.Project
	for _, p := range projects {
		if nameSet[p.Name] {
			filtered = append(filtered, p)
		}
	}
	return filtered
}

func printProgress(events <-chan api.TaskEvent, style string) {
	successStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	failStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	cachedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	runningStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("12"))

	for event := range events {
		taskID := fmt.Sprintf("%s:%s", event.Project, event.Task)

		switch event.Type {
		case api.TaskStarted:
			if style != "errors-only" {
				fmt.Printf("%s %s\n", runningStyle.Render("▶"), taskID)
			}

		case api.TaskCompleted:
			if style != "errors-only" {
				fmt.Printf("%s %s %s\n",
					successStyle.Render("✓"),
					taskID,
					lipgloss.NewStyle().Faint(true).Render(fmt.Sprintf("(%s)", event.Duration.Round(time.Millisecond))))
			}

		case api.TaskCached:
			if style != "errors-only" {
				fmt.Printf("%s %s %s\n",
					cachedStyle.Render("●"),
					taskID,
					lipgloss.NewStyle().Faint(true).Render("[cached]"))
			}

		case api.TaskFailed:
			fmt.Printf("%s %s %s\n",
				failStyle.Render("✗"),
				taskID,
				lipgloss.NewStyle().Faint(true).Render(fmt.Sprintf("(%s)", event.Duration.Round(time.Millisecond))))

			if event.Stderr != "" {
				fmt.Println(lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render(event.Stderr))
			}
			if event.Stdout != "" && event.Stderr == "" {
				fmt.Println(event.Stdout)
			}
		}
	}
}

func printSummary(stats graph.TaskStats, duration time.Duration, err error) {
	successStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	failStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9"))
	dimStyle := lipgloss.NewStyle().Faint(true)

	var statusLine string
	if err != nil {
		statusLine = failStyle.Render("FAILED")
	} else {
		statusLine = successStyle.Render("SUCCESS")
	}

	fmt.Printf("─────────────────────────────────────────\n")
	fmt.Printf(" %s in %s\n", statusLine, duration.Round(time.Millisecond))
	fmt.Printf(" %s\n", dimStyle.Render(fmt.Sprintf(
		"Tasks: %d completed, %d cached, %d failed, %d skipped",
		stats.Completed, stats.Cached, stats.Failed, stats.Skipped,
	)))
}
