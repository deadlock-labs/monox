// Package runner provides parallel task execution for monox.
package runner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/deadlock-labs/monox/internal/cache"
	"github.com/deadlock-labs/monox/internal/graph"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/rs/zerolog/log"
)

// Runner executes tasks in parallel with caching support.
type Runner struct {
	workspaceRoot string
	cache         cache.Cache
	hasher        *cache.Hasher
	parallelism   int
	dryRun        bool
	verbose       bool
	failFast      bool

	events chan api.TaskEvent
}

// Config holds runner configuration.
type Config struct {
	WorkspaceRoot string
	Cache         cache.Cache
	Hasher        *cache.Hasher
	Parallelism   int
	DryRun        bool
	Verbose       bool
	FailFast      bool
}

// NewRunner creates a new task runner.
func NewRunner(cfg Config) *Runner {
	if cfg.Parallelism <= 0 {
		cfg.Parallelism = 4
	}

	return &Runner{
		workspaceRoot: cfg.WorkspaceRoot,
		cache:         cfg.Cache,
		hasher:        cfg.Hasher,
		parallelism:   cfg.Parallelism,
		dryRun:        cfg.DryRun,
		verbose:       cfg.Verbose,
		failFast:      cfg.FailFast,
		events:        make(chan api.TaskEvent, 100),
	}
}

// Events returns the event channel.
func (r *Runner) Events() <-chan api.TaskEvent {
	return r.events
}

// Run executes all tasks in the task graph.
func (r *Runner) Run(ctx context.Context, taskGraph *graph.TaskGraph) error {
	defer close(r.events)

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, r.parallelism)
	errChan := make(chan error, taskGraph.Size())
	stopChan := make(chan struct{})
	var stopOnce sync.Once

	for !taskGraph.AllComplete() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-stopChan:
			return fmt.Errorf("execution stopped due to task failure")
		default:
		}

		readyTasks := taskGraph.GetReadyTasks()
		if len(readyTasks) == 0 {
			if taskGraph.HasFailures() {
				break
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}

		for _, task := range readyTasks {
			select {
			case <-stopChan:
				return fmt.Errorf("execution stopped due to task failure")
			default:
			}

			taskGraph.SetStatus(task.ID, graph.TaskRunning)

			wg.Add(1)
			go func(t *graph.TaskNode) {
				defer wg.Done()

				semaphore <- struct{}{}
				defer func() { <-semaphore }()

				err := r.runTask(ctx, taskGraph, t)
				if err != nil {
					errChan <- fmt.Errorf("task %s failed: %w", t.ID, err)
					if r.failFast {
						stopOnce.Do(func() { close(stopChan) })
					}
				}
			}(task)
		}
	}

	wg.Wait()
	close(errChan)

	var errs []error
	for err := range errChan {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		return fmt.Errorf("%d task(s) failed", len(errs))
	}

	return nil
}

// runTask executes a single task.
func (r *Runner) runTask(ctx context.Context, taskGraph *graph.TaskGraph, node *graph.TaskNode) error {
	startTime := time.Now()

	r.events <- api.TaskEvent{
		Type:      api.TaskStarted,
		TaskID:    node.ID.String(),
		Project:   node.Project.Name,
		Task:      node.Task.Name,
		Timestamp: startTime,
	}

	var depHashes []string
	for _, dep := range node.Dependencies {
		if depNode, ok := taskGraph.GetTask(dep); ok {
			depHashes = append(depHashes, depNode.Hash)
		}
	}

	hash, err := r.hasher.ComputeTaskHash(ctx, node.Project, node.Task, depHashes, nil)
	if err != nil {
		log.Warn().Err(err).Str("task", node.ID.String()).Msg("Failed to compute hash")
	}
	taskGraph.SetHash(node.ID, hash)

	if hash != "" && r.cache != nil {
		if cached, err := r.cache.Has(ctx, hash); err == nil && cached {
			log.Debug().Str("task", node.ID.String()).Str("hash", hash).Msg("Cache hit")

			if err := r.cache.RestoreOutputs(ctx, hash, node.Project.Path); err != nil {
				log.Warn().Err(err).Msg("Failed to restore cached outputs")
			}

			taskGraph.SetStatus(node.ID, graph.TaskCached)
			taskGraph.SetCached(node.ID, true)

			r.events <- api.TaskEvent{
				Type:      api.TaskCached,
				TaskID:    node.ID.String(),
				Project:   node.Project.Name,
				Task:      node.Task.Name,
				Duration:  time.Since(startTime),
				Timestamp: time.Now(),
			}

			return nil
		}
	}

	if r.dryRun {
		log.Info().Str("task", node.ID.String()).Msg("Dry run - would execute")
		taskGraph.SetStatus(node.ID, graph.TaskCompleted)
		return nil
	}

	stdout, stderr, err := r.executeCommand(ctx, node)

	duration := time.Since(startTime)

	if err != nil {
		taskGraph.SetStatus(node.ID, graph.TaskFailed)

		r.events <- api.TaskEvent{
			Type:      api.TaskFailed,
			TaskID:    node.ID.String(),
			Project:   node.Project.Name,
			Task:      node.Task.Name,
			Duration:  duration,
			Error:     err,
			Stdout:    stdout,
			Stderr:    stderr,
			Timestamp: time.Now(),
		}

		return err
	}

	taskGraph.SetStatus(node.ID, graph.TaskCompleted)

	if hash != "" && r.cache != nil {
		entry := &api.CacheEntry{
			Hash:      hash,
			Project:   node.Project.Name,
			Task:      node.Task.Name,
			Timestamp: time.Now(),
			Duration:  duration,
			Stdout:    stdout,
			Stderr:    stderr,
		}

		// Prepend project path to outputs for caching
		var fullOutputs []string
		for _, output := range node.Task.Outputs {
			fullOutputs = append(fullOutputs, filepath.Join(node.Project.Path, output))
		}

		if err := r.cache.Put(ctx, entry, fullOutputs); err != nil {
			log.Warn().Err(err).Str("task", node.ID.String()).Msg("Failed to cache result")
		}
	}

	r.events <- api.TaskEvent{
		Type:      api.TaskCompleted,
		TaskID:    node.ID.String(),
		Project:   node.Project.Name,
		Task:      node.Task.Name,
		Duration:  duration,
		Stdout:    stdout,
		Stderr:    stderr,
		Timestamp: time.Now(),
	}

	return nil
}

// executeCommand runs the task command.
func (r *Runner) executeCommand(ctx context.Context, node *graph.TaskNode) (string, string, error) {
	projectPath := filepath.Join(r.workspaceRoot, node.Project.Path)

	cmd := exec.CommandContext(ctx, node.Task.Command, node.Task.Args...)
	cmd.Dir = projectPath

	env := os.Environ()
	for k, v := range node.Task.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	env = append(env, fmt.Sprintf("MONOX_PROJECT=%s", node.Project.Name))
	env = append(env, fmt.Sprintf("MONOX_TASK=%s", node.Task.Name))
	env = append(env, fmt.Sprintf("MONOX_PROJECT_PATH=%s", projectPath))
	cmd.Env = env

	var stdout, stderr bytes.Buffer

	if r.verbose {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	} else {
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
	}

	log.Debug().
		Str("project", node.Project.Name).
		Str("task", node.Task.Name).
		Str("command", node.Task.Command).
		Strs("args", node.Task.Args).
		Str("cwd", projectPath).
		Msg("Executing command")

	err := cmd.Run()

	return stdout.String(), stderr.String(), err
}

// RunSingle executes a single task without the full graph machinery.
func (r *Runner) RunSingle(ctx context.Context, project *api.Project, task api.Task) error {
	projectPath := filepath.Join(r.workspaceRoot, project.Path)

	cmd := exec.CommandContext(ctx, task.Command, task.Args...)
	cmd.Dir = projectPath
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	env := os.Environ()
	for k, v := range task.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = env

	return cmd.Run()
}

// Result holds the result of a task run.
type Result struct {
	Stats    graph.TaskStats
	Duration time.Duration
	Errors   []error
}

// RunWithResult executes tasks and returns detailed results.
func (r *Runner) RunWithResult(ctx context.Context, taskGraph *graph.TaskGraph) (*Result, error) {
	startTime := time.Now()

	err := r.Run(ctx, taskGraph)

	result := &Result{
		Stats:    taskGraph.GetStats(),
		Duration: time.Since(startTime),
	}

	if err != nil {
		result.Errors = append(result.Errors, err)
	}

	return result, err
}
