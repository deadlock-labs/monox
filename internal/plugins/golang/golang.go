// Package golang provides the Go language plugin for monox.
package golang

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/deadlock-labs/monox/internal/plugins"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/rs/zerolog/log"
	"golang.org/x/mod/modfile"
)

func init() {
	plugins.Register(&GoPlugin{})
}

// GoPlugin implements the LanguagePlugin interface for Go.
type GoPlugin struct{}

// Name returns the plugin name.
func (p *GoPlugin) Name() string {
	return "go"
}

// DetectProject checks if a directory contains a Go project.
func (p *GoPlugin) DetectProject(path string) bool {
	goMod := filepath.Join(path, "go.mod")
	_, err := os.Stat(goMod)
	return err == nil
}

// GetDependencies extracts dependencies from a Go project.
func (p *GoPlugin) GetDependencies(ctx context.Context, project *api.Project, workspaceRoot string) ([]api.Dependency, error) {
	projectPath := filepath.Join(workspaceRoot, project.Path)
	goModPath := filepath.Join(projectPath, "go.mod")

	data, err := os.ReadFile(goModPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read go.mod: %w", err)
	}

	modFile, err := modfile.Parse(goModPath, data, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to parse go.mod: %w", err)
	}

	var deps []api.Dependency

	for _, req := range modFile.Require {
		if req.Indirect {
			continue
		}

		dep := api.Dependency{
			Name:    req.Mod.Path,
			Version: req.Mod.Version,
			Type:    "external",
		}

		if strings.HasPrefix(req.Mod.Path, modFile.Module.Mod.Path) ||
			isWorkspaceDep(req.Mod.Path, workspaceRoot) {
			dep.Type = "internal"
		}

		deps = append(deps, dep)
	}

	for _, rep := range modFile.Replace {
		if strings.HasPrefix(rep.New.Path, ".") || strings.HasPrefix(rep.New.Path, "/") {
			deps = append(deps, api.Dependency{
				Name: rep.Old.Path,
				Type: "internal",
			})
		}
	}

	return deps, nil
}

// GetDefaultTasks returns default tasks for Go projects.
func (p *GoPlugin) GetDefaultTasks(project *api.Project) []api.Task {
	return []api.Task{
		{
			Name:    "build",
			Command: "go",
			Args:    []string{"build", "./..."},
			Inputs:  []string{"**/*.go", "go.mod", "go.sum"},
			Outputs: []string{},
		},
		{
			Name:    "test",
			Command: "go",
			Args:    []string{"test", "-v", "./..."},
			Inputs:  []string{"**/*.go", "go.mod", "go.sum"},
			Outputs: []string{},
		},
		{
			Name:    "lint",
			Command: "golangci-lint",
			Args:    []string{"run"},
			Inputs:  []string{"**/*.go", "go.mod", ".golangci.yml", ".golangci.yaml"},
			Outputs: []string{},
		},
		{
			Name:    "fmt",
			Command: "go",
			Args:    []string{"fmt", "./..."},
			Inputs:  []string{"**/*.go"},
			Outputs: []string{},
		},
		{
			Name:    "vet",
			Command: "go",
			Args:    []string{"vet", "./..."},
			Inputs:  []string{"**/*.go", "go.mod"},
			Outputs: []string{},
		},
		{
			Name:    "mod-tidy",
			Command: "go",
			Args:    []string{"mod", "tidy"},
			Inputs:  []string{"go.mod", "go.sum", "**/*.go"},
			Outputs: []string{"go.mod", "go.sum"},
		},
	}
}

// InferProjectConfig infers project configuration from the filesystem.
func (p *GoPlugin) InferProjectConfig(projectPath string, workspaceRoot string) (*api.Project, error) {
	goModPath := filepath.Join(projectPath, "go.mod")
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read go.mod: %w", err)
	}

	modFile, err := modfile.Parse(goModPath, data, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to parse go.mod: %w", err)
	}

	relPath, err := filepath.Rel(workspaceRoot, projectPath)
	if err != nil {
		relPath = projectPath
	}

	name := filepath.Base(modFile.Module.Mod.Path)
	if relPath != "." && relPath != "" {
		name = filepath.Base(relPath)
	}

	project := &api.Project{
		Name:     name,
		Path:     relPath,
		Language: "go",
		Tasks:    p.GetDefaultTasks(nil),
		Metadata: map[string]string{
			"module":     modFile.Module.Mod.Path,
			"go_version": modFile.Go.Version,
		},
	}

	return project, nil
}

// ValidateProject validates a Go project configuration.
func (p *GoPlugin) ValidateProject(project *api.Project, workspaceRoot string) []error {
	var errs []error

	projectPath := filepath.Join(workspaceRoot, project.Path)
	goModPath := filepath.Join(projectPath, "go.mod")

	if _, err := os.Stat(goModPath); err != nil {
		errs = append(errs, fmt.Errorf("go.mod not found in %s", project.Path))
	}

	return errs
}

// isWorkspaceDep checks if a module path corresponds to a workspace project.
func isWorkspaceDep(modPath, workspaceRoot string) bool {
	cmd := exec.Command("go", "list", "-m", "-json", "all")
	cmd.Dir = workspaceRoot

	output, err := cmd.Output()
	if err != nil {
		return false
	}

	decoder := json.NewDecoder(strings.NewReader(string(output)))
	for decoder.More() {
		var mod struct {
			Path string `json:"Path"`
			Dir  string `json:"Dir"`
		}
		if err := decoder.Decode(&mod); err != nil {
			continue
		}
		if mod.Path == modPath && strings.HasPrefix(mod.Dir, workspaceRoot) {
			return true
		}
	}

	return false
}

// RunTask executes a task for a Go project.
func (p *GoPlugin) RunTask(ctx context.Context, project *api.Project, task api.Task, workspaceRoot string) error {
	projectPath := filepath.Join(workspaceRoot, project.Path)

	cmd := exec.CommandContext(ctx, task.Command, task.Args...)
	cmd.Dir = projectPath
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	env := os.Environ()
	for k, v := range task.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = env

	log.Debug().
		Str("project", project.Name).
		Str("task", task.Name).
		Str("command", task.Command).
		Strs("args", task.Args).
		Msg("Running Go task")

	return cmd.Run()
}
