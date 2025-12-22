// Package nodejs provides the Node.js/TypeScript language plugin for monox.
package nodejs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/deadlock-labs/monox/internal/plugins"
	"github.com/deadlock-labs/monox/pkg/api"
)

func init() {
	plugins.Register(&NodePlugin{})
}

// NodePlugin implements the LanguagePlugin interface for Node.js/TypeScript.
type NodePlugin struct{}

// PackageJSON represents the package.json structure.
type PackageJSON struct {
	Name            string            `json:"name"`
	Version         string            `json:"version"`
	Main            string            `json:"main"`
	Module          string            `json:"module"`
	Types           string            `json:"types"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	PeerDeps        map[string]string `json:"peerDependencies"`
	Workspaces      interface{}       `json:"workspaces"`
}

// Name returns the plugin name.
func (p *NodePlugin) Name() string {
	return "nodejs"
}

// DetectProject checks if a directory contains a Node.js project.
func (p *NodePlugin) DetectProject(path string) bool {
	packageJSON := filepath.Join(path, "package.json")
	if _, err := os.Stat(packageJSON); err == nil {
		projectYAML := filepath.Join(path, "project.yaml")
		if _, err := os.Stat(projectYAML); err == nil {
			return true
		}
		if hasNodeProjectFiles(path) {
			return true
		}
	}
	return false
}

func hasNodeProjectFiles(path string) bool {
	indicators := []string{
		"vite.config.ts",
		"vite.config.js",
		"next.config.js",
		"next.config.mjs",
		"angular.json",
		"tsconfig.json",
		"webpack.config.js",
	}
	for _, ind := range indicators {
		if _, err := os.Stat(filepath.Join(path, ind)); err == nil {
			return true
		}
	}
	return false
}

// GetDependencies extracts dependencies from a Node.js project.
func (p *NodePlugin) GetDependencies(ctx context.Context, project *api.Project, workspaceRoot string) ([]api.Dependency, error) {
	projectPath := filepath.Join(workspaceRoot, project.Path)
	pkg, err := readPackageJSON(projectPath)
	if err != nil {
		return nil, err
	}

	var deps []api.Dependency

	for name, version := range pkg.Dependencies {
		deps = append(deps, api.Dependency{
			Name:    name,
			Version: version,
			Type:    "external",
		})
	}

	for name, version := range pkg.DevDependencies {
		deps = append(deps, api.Dependency{
			Name:    name,
			Version: version,
			Type:    "dev",
		})
	}

	return deps, nil
}

// GetDefaultTasks returns default tasks for Node.js projects.
func (p *NodePlugin) GetDefaultTasks(project *api.Project) []api.Task {
	projectPath := project.Path
	pkg, err := readPackageJSON(projectPath)
	if err != nil {
		return defaultNodeTasks()
	}

	var tasks []api.Task

	scriptMappings := map[string]struct {
		cache    bool
		inputs   []string
		outputs  []string
		dependOn []string
	}{
		"build": {
			cache:    true,
			inputs:   []string{"src/**/*", "package.json", "tsconfig.json", "vite.config.*"},
			outputs:  []string{"dist"},
			dependOn: []string{"^build"},
		},
		"test": {
			cache:  true,
			inputs: []string{"src/**/*", "**/*.spec.*", "**/*.test.*"},
		},
		"lint": {
			cache:  true,
			inputs: []string{"src/**/*", ".eslintrc*"},
		},
		"dev": {
			cache: false,
		},
		"start": {
			cache: false,
		},
	}

	for scriptName := range pkg.Scripts {
		task := api.Task{
			Name:    scriptName,
			Command: "npm",
			Args:    []string{"run", scriptName},
		}

		if mapping, ok := scriptMappings[scriptName]; ok {
			task.Cache = mapping.cache
			task.Inputs = mapping.inputs
			task.Outputs = mapping.outputs
			task.DependsOn = mapping.dependOn
		}

		tasks = append(tasks, task)
	}

	if len(tasks) == 0 {
		return defaultNodeTasks()
	}

	return tasks
}

func defaultNodeTasks() []api.Task {
	return []api.Task{
		{
			Name:      "build",
			Command:   "npm",
			Args:      []string{"run", "build"},
			Cache:     true,
			Inputs:    []string{"src/**/*", "package.json"},
			Outputs:   []string{"dist"},
			DependsOn: []string{"^build"},
		},
		{
			Name:    "test",
			Command: "npm",
			Args:    []string{"run", "test"},
			Cache:   true,
			Inputs:  []string{"src/**/*"},
		},
		{
			Name:    "lint",
			Command: "npm",
			Args:    []string{"run", "lint"},
			Cache:   true,
		},
	}
}

// InferProjectConfig infers project configuration from the filesystem.
func (p *NodePlugin) InferProjectConfig(projectPath string, workspaceRoot string) (*api.Project, error) {
	pkg, err := readPackageJSON(projectPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read package.json: %w", err)
	}

	relPath, err := filepath.Rel(workspaceRoot, projectPath)
	if err != nil {
		relPath = projectPath
	}

	projectName := pkg.Name
	if projectName == "" {
		projectName = filepath.Base(projectPath)
	}

	projectType := api.ProjectTypeLibrary
	if strings.Contains(relPath, "apps") || hasAppIndicator(projectPath) {
		projectType = api.ProjectTypeApplication
	}

	project := &api.Project{
		Name:     projectName,
		Path:     relPath,
		Language: "nodejs",
		Type:     projectType,
		Metadata: map[string]string{
			"framework": detectFramework(pkg),
		},
	}

	project.Tasks = p.GetDefaultTasks(project)

	return project, nil
}

func hasAppIndicator(path string) bool {
	indicators := []string{
		"index.html",
		"public/index.html",
		"src/main.tsx",
		"src/main.ts",
		"src/index.tsx",
		"pages",
		"app",
	}
	for _, ind := range indicators {
		if _, err := os.Stat(filepath.Join(path, ind)); err == nil {
			return true
		}
	}
	return false
}

func detectFramework(pkg *PackageJSON) string {
	allDeps := make(map[string]string)
	for k, v := range pkg.Dependencies {
		allDeps[k] = v
	}
	for k, v := range pkg.DevDependencies {
		allDeps[k] = v
	}

	if _, ok := allDeps["next"]; ok {
		return "nextjs"
	}
	if _, ok := allDeps["@angular/core"]; ok {
		return "angular"
	}
	if _, ok := allDeps["vue"]; ok {
		return "vue"
	}
	if _, ok := allDeps["react"]; ok {
		return "react"
	}
	if _, ok := allDeps["@nestjs/core"]; ok {
		return "nestjs"
	}
	if _, ok := allDeps["express"]; ok {
		return "express"
	}
	return "node"
}

// ValidateProject validates a Node.js project configuration.
func (p *NodePlugin) ValidateProject(project *api.Project, workspaceRoot string) []error {
	var errs []error

	projectPath := filepath.Join(workspaceRoot, project.Path)

	if _, err := os.Stat(filepath.Join(projectPath, "package.json")); os.IsNotExist(err) {
		errs = append(errs, fmt.Errorf("package.json not found in %s", project.Path))
	}

	return errs
}

func readPackageJSON(dir string) (*PackageJSON, error) {
	packageJSONPath := filepath.Join(dir, "package.json")
	data, err := os.ReadFile(packageJSONPath)
	if err != nil {
		return nil, err
	}

	var pkg PackageJSON
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}

	return &pkg, nil
}
