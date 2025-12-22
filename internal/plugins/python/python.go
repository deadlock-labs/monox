// Package python provides the Python language plugin for monox.
package python

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/deadlock-labs/monox/internal/plugins"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/pelletier/go-toml/v2"
	"github.com/rs/zerolog/log"
)

func init() {
	plugins.Register(&PythonPlugin{})
}

// PythonPlugin implements the LanguagePlugin interface for Python.
type PythonPlugin struct{}

// Name returns the plugin name.
func (p *PythonPlugin) Name() string {
	return "python"
}

// DetectProject checks if a directory contains a Python project.
func (p *PythonPlugin) DetectProject(path string) bool {
	markers := []string{
		"pyproject.toml",
		"setup.py",
		"setup.cfg",
		"requirements.txt",
		"Pipfile",
		"poetry.lock",
	}

	for _, marker := range markers {
		if _, err := os.Stat(filepath.Join(path, marker)); err == nil {
			return true
		}
	}

	return false
}

// GetDependencies extracts dependencies from a Python project.
func (p *PythonPlugin) GetDependencies(ctx context.Context, project *api.Project, workspaceRoot string) ([]api.Dependency, error) {
	projectPath := filepath.Join(workspaceRoot, project.Path)
	var deps []api.Dependency

	if pyprojectDeps, err := p.parsePyproject(projectPath); err == nil {
		deps = append(deps, pyprojectDeps...)
	}

	if reqDeps, err := p.parseRequirements(projectPath); err == nil {
		deps = append(deps, reqDeps...)
	}

	return deps, nil
}

// GetDefaultTasks returns default tasks for Python projects.
func (p *PythonPlugin) GetDefaultTasks(project *api.Project) []api.Task {
	return []api.Task{
		{
			Name:    "test",
			Command: "pytest",
			Args:    []string{"-v"},
			Inputs:  []string{"**/*.py", "pyproject.toml", "setup.py", "requirements*.txt"},
			Outputs: []string{".pytest_cache", "htmlcov"},
		},
		{
			Name:    "lint",
			Command: "ruff",
			Args:    []string{"check", "."},
			Inputs:  []string{"**/*.py", "pyproject.toml", "ruff.toml"},
			Outputs: []string{},
		},
		{
			Name:    "format",
			Command: "ruff",
			Args:    []string{"format", "."},
			Inputs:  []string{"**/*.py", "pyproject.toml"},
			Outputs: []string{},
		},
		{
			Name:    "typecheck",
			Command: "mypy",
			Args:    []string{"."},
			Inputs:  []string{"**/*.py", "pyproject.toml", "mypy.ini"},
			Outputs: []string{".mypy_cache"},
		},
		{
			Name:    "build",
			Command: "python",
			Args:    []string{"-m", "build"},
			Inputs:  []string{"**/*.py", "pyproject.toml", "setup.py", "setup.cfg", "MANIFEST.in"},
			Outputs: []string{"dist"},
		},
		{
			Name:    "install",
			Command: "pip",
			Args:    []string{"install", "-e", "."},
			Inputs:  []string{"pyproject.toml", "setup.py", "requirements*.txt"},
			Outputs: []string{},
		},
	}
}

// InferProjectConfig infers project configuration from the filesystem.
func (p *PythonPlugin) InferProjectConfig(projectPath string, workspaceRoot string) (*api.Project, error) {
	relPath, err := filepath.Rel(workspaceRoot, projectPath)
	if err != nil {
		relPath = projectPath
	}

	name := filepath.Base(projectPath)

	pyprojectPath := filepath.Join(projectPath, "pyproject.toml")
	if data, err := os.ReadFile(pyprojectPath); err == nil {
		var pyproject struct {
			Project struct {
				Name    string `toml:"name"`
				Version string `toml:"version"`
			} `toml:"project"`
			Tool struct {
				Poetry struct {
					Name    string `toml:"name"`
					Version string `toml:"version"`
				} `toml:"poetry"`
			} `toml:"tool"`
		}
		if err := toml.Unmarshal(data, &pyproject); err == nil {
			if pyproject.Project.Name != "" {
				name = pyproject.Project.Name
			} else if pyproject.Tool.Poetry.Name != "" {
				name = pyproject.Tool.Poetry.Name
			}
		}
	}

	project := &api.Project{
		Name:     name,
		Path:     relPath,
		Language: "python",
		Tasks:    p.GetDefaultTasks(nil),
		Metadata: map[string]string{
			"package_manager": p.detectPackageManager(projectPath),
		},
	}

	return project, nil
}

// ValidateProject validates a Python project configuration.
func (p *PythonPlugin) ValidateProject(project *api.Project, workspaceRoot string) []error {
	var errs []error

	projectPath := filepath.Join(workspaceRoot, project.Path)

	if !p.DetectProject(projectPath) {
		errs = append(errs, fmt.Errorf("no Python project markers found in %s", project.Path))
	}

	return errs
}

func (p *PythonPlugin) parsePyproject(projectPath string) ([]api.Dependency, error) {
	pyprojectPath := filepath.Join(projectPath, "pyproject.toml")
	data, err := os.ReadFile(pyprojectPath)
	if err != nil {
		return nil, err
	}

	var pyproject struct {
		Project struct {
			Dependencies []string `toml:"dependencies"`
		} `toml:"project"`
		Tool struct {
			Poetry struct {
				Dependencies map[string]interface{} `toml:"dependencies"`
			} `toml:"poetry"`
		} `toml:"tool"`
	}

	if err := toml.Unmarshal(data, &pyproject); err != nil {
		return nil, err
	}

	var deps []api.Dependency

	for _, dep := range pyproject.Project.Dependencies {
		name := strings.Split(dep, ">=")[0]
		name = strings.Split(name, "==")[0]
		name = strings.Split(name, "<")[0]
		name = strings.Split(name, ">")[0]
		name = strings.Split(name, "[")[0]
		name = strings.TrimSpace(name)

		if name != "" {
			deps = append(deps, api.Dependency{
				Name: name,
				Type: "external",
			})
		}
	}

	for name := range pyproject.Tool.Poetry.Dependencies {
		if name != "python" {
			deps = append(deps, api.Dependency{
				Name: name,
				Type: "external",
			})
		}
	}

	return deps, nil
}

func (p *PythonPlugin) parseRequirements(projectPath string) ([]api.Dependency, error) {
	reqPath := filepath.Join(projectPath, "requirements.txt")
	file, err := os.Open(reqPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var deps []api.Dependency
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue
		}

		name := strings.Split(line, ">=")[0]
		name = strings.Split(name, "==")[0]
		name = strings.Split(name, "<")[0]
		name = strings.Split(name, ">")[0]
		name = strings.Split(name, "[")[0]
		name = strings.TrimSpace(name)

		if name != "" {
			deps = append(deps, api.Dependency{
				Name: name,
				Type: "external",
			})
		}
	}

	return deps, scanner.Err()
}

func (p *PythonPlugin) detectPackageManager(projectPath string) string {
	if _, err := os.Stat(filepath.Join(projectPath, "poetry.lock")); err == nil {
		return "poetry"
	}
	if _, err := os.Stat(filepath.Join(projectPath, "Pipfile")); err == nil {
		return "pipenv"
	}
	if _, err := os.Stat(filepath.Join(projectPath, "pdm.lock")); err == nil {
		return "pdm"
	}
	if _, err := os.Stat(filepath.Join(projectPath, "uv.lock")); err == nil {
		return "uv"
	}
	return "pip"
}

// RunTask executes a task for a Python project.
func (p *PythonPlugin) RunTask(ctx context.Context, project *api.Project, task api.Task, workspaceRoot string) error {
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
		Msg("Running Python task")

	return cmd.Run()
}
