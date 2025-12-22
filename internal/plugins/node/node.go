// Package node provides plugin support for Node.js/TypeScript projects.
package node

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Framework represents a detected JavaScript framework.
type Framework string

const (
	FrameworkReact   Framework = "react"
	FrameworkAngular Framework = "angular"
	FrameworkVue     Framework = "vue"
	FrameworkNextJS  Framework = "nextjs"
	FrameworkNuxt    Framework = "nuxt"
	FrameworkNestJS  Framework = "nestjs"
	FrameworkExpress Framework = "express"
	FrameworkNode    Framework = "node"
)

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

// Plugin provides Node.js/TypeScript project support.
type Plugin struct {
	RootDir string
}

// NewPlugin creates a new Node.js plugin.
func NewPlugin(rootDir string) *Plugin {
	return &Plugin{RootDir: rootDir}
}

// Detect checks if a directory is a Node.js project.
func (p *Plugin) Detect(dir string) bool {
	packageJSONPath := filepath.Join(dir, "package.json")
	_, err := os.Stat(packageJSONPath)
	return err == nil
}

// ReadPackageJSON reads and parses a package.json file.
func (p *Plugin) ReadPackageJSON(dir string) (*PackageJSON, error) {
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

// DetectFramework detects the JavaScript framework used in a project.
func (p *Plugin) DetectFramework(dir string) (Framework, error) {
	pkg, err := p.ReadPackageJSON(dir)
	if err != nil {
		return FrameworkNode, err
	}

	allDeps := make(map[string]string)
	for k, v := range pkg.Dependencies {
		allDeps[k] = v
	}
	for k, v := range pkg.DevDependencies {
		allDeps[k] = v
	}

	// Check for specific frameworks
	if _, ok := allDeps["next"]; ok {
		return FrameworkNextJS, nil
	}
	if _, ok := allDeps["nuxt"]; ok {
		return FrameworkNuxt, nil
	}
	if _, ok := allDeps["@angular/core"]; ok {
		return FrameworkAngular, nil
	}
	if _, ok := allDeps["@nestjs/core"]; ok {
		return FrameworkNestJS, nil
	}
	if _, ok := allDeps["vue"]; ok {
		return FrameworkVue, nil
	}
	if _, ok := allDeps["react"]; ok {
		return FrameworkReact, nil
	}
	if _, ok := allDeps["express"]; ok {
		return FrameworkExpress, nil
	}

	return FrameworkNode, nil
}

// InferredTask represents a task inferred from package.json.
type InferredTask struct {
	Name     string
	Command  string
	Args     []string
	Inputs   []string
	Outputs  []string
	Cache    bool
	DependOn []string
}

// InferTasks infers tasks from a package.json file.
func (p *Plugin) InferTasks(dir string) ([]InferredTask, error) {
	pkg, err := p.ReadPackageJSON(dir)
	if err != nil {
		return nil, err
	}

	framework, _ := p.DetectFramework(dir)
	var tasks []InferredTask

	pm := p.DetectPackageManager(dir)
	runCmd := "npm"
	runArgs := []string{"run"}
	if pm == "yarn" {
		runCmd = "yarn"
		runArgs = []string{}
	} else if pm == "pnpm" {
		runCmd = "pnpm"
		runArgs = []string{"run"}
	}

	for name, script := range pkg.Scripts {
		task := InferredTask{
			Name:    name,
			Command: runCmd,
			Args:    append(runArgs, name),
		}

		// Infer task properties based on name and script content
		switch name {
		case "build":
			task.Cache = true
			task.DependOn = []string{"^build"}
			task.Inputs = inferBuildInputs(framework)
			task.Outputs = inferBuildOutputs(framework, script)
		case "test":
			task.Cache = true
			task.Inputs = []string{"src/**/*", "**/*.spec.*", "**/*.test.*"}
		case "lint":
			task.Cache = true
			task.Inputs = []string{"src/**/*", ".eslintrc*", "tsconfig.json"}
		case "dev", "start", "serve":
			task.Cache = false
		case "e2e":
			task.Cache = true
			task.DependOn = []string{"build"}
		}

		tasks = append(tasks, task)
	}

	return tasks, nil
}

// DetectPackageManager detects which package manager is used.
func (p *Plugin) DetectPackageManager(dir string) string {
	// Check for lock files
	if _, err := os.Stat(filepath.Join(dir, "pnpm-lock.yaml")); err == nil {
		return "pnpm"
	}
	if _, err := os.Stat(filepath.Join(dir, "yarn.lock")); err == nil {
		return "yarn"
	}
	if _, err := os.Stat(filepath.Join(dir, "package-lock.json")); err == nil {
		return "npm"
	}
	if _, err := os.Stat(filepath.Join(dir, "bun.lockb")); err == nil {
		return "bun"
	}
	return "npm"
}

// Dependency represents a project dependency.
type Dependency struct {
	Name    string
	Version string
	Type    string // dependencies, devDependencies, peerDependencies
}

// InferDependencies infers local workspace dependencies.
func (p *Plugin) InferDependencies(dir string, workspaceProjects map[string]string) ([]string, error) {
	pkg, err := p.ReadPackageJSON(dir)
	if err != nil {
		return nil, err
	}

	var deps []string
	allDeps := make(map[string]string)
	for k, v := range pkg.Dependencies {
		allDeps[k] = v
	}
	for k, v := range pkg.DevDependencies {
		allDeps[k] = v
	}
	for k, v := range pkg.PeerDeps {
		allDeps[k] = v
	}

	for depName := range allDeps {
		// Check if this is a workspace dependency
		if _, ok := workspaceProjects[depName]; ok {
			deps = append(deps, depName)
		}
	}

	return deps, nil
}

// IsMonorepo checks if the directory is a Node.js monorepo root.
func (p *Plugin) IsMonorepo(dir string) bool {
	pkg, err := p.ReadPackageJSON(dir)
	if err != nil {
		return false
	}

	// Check for workspaces field
	if pkg.Workspaces != nil {
		return true
	}

	// Check for common monorepo config files
	monorepoFiles := []string{
		"lerna.json",
		"nx.json",
		"turbo.json",
		"pnpm-workspace.yaml",
		"rush.json",
	}

	for _, file := range monorepoFiles {
		if _, err := os.Stat(filepath.Join(dir, file)); err == nil {
			return true
		}
	}

	return false
}

// GetWorkspacePatterns returns workspace patterns from package.json.
func (p *Plugin) GetWorkspacePatterns(dir string) ([]string, error) {
	pkg, err := p.ReadPackageJSON(dir)
	if err != nil {
		return nil, err
	}

	if pkg.Workspaces == nil {
		return nil, nil
	}

	// Handle both array and object formats
	switch ws := pkg.Workspaces.(type) {
	case []interface{}:
		patterns := make([]string, len(ws))
		for i, w := range ws {
			if s, ok := w.(string); ok {
				patterns[i] = s
			}
		}
		return patterns, nil
	case map[string]interface{}:
		if packages, ok := ws["packages"].([]interface{}); ok {
			patterns := make([]string, len(packages))
			for i, w := range packages {
				if s, ok := w.(string); ok {
					patterns[i] = s
				}
			}
			return patterns, nil
		}
	}

	return nil, nil
}

// IsTypeScript checks if the project uses TypeScript.
func (p *Plugin) IsTypeScript(dir string) bool {
	// Check for tsconfig.json
	if _, err := os.Stat(filepath.Join(dir, "tsconfig.json")); err == nil {
		return true
	}

	// Check for TypeScript in dependencies
	pkg, err := p.ReadPackageJSON(dir)
	if err != nil {
		return false
	}

	if _, ok := pkg.DevDependencies["typescript"]; ok {
		return true
	}
	if _, ok := pkg.Dependencies["typescript"]; ok {
		return true
	}

	return false
}

func inferBuildInputs(framework Framework) []string {
	base := []string{"src/**/*", "package.json", "tsconfig.json"}

	switch framework {
	case FrameworkNextJS:
		return append(base, "next.config.*", "app/**/*", "pages/**/*", "public/**/*")
	case FrameworkAngular:
		return append(base, "angular.json", "*.html", "*.scss", "*.css")
	case FrameworkReact:
		return append(base, "vite.config.*", "public/**/*", "index.html")
	case FrameworkVue:
		return append(base, "vite.config.*", "public/**/*", "index.html")
	default:
		return base
	}
}

func inferBuildOutputs(framework Framework, script string) []string {
	switch framework {
	case FrameworkNextJS:
		return []string{".next"}
	case FrameworkAngular:
		return []string{"dist"}
	default:
		// Try to infer from script
		if strings.Contains(script, "vite build") {
			return []string{"dist"}
		}
		if strings.Contains(script, "tsc") {
			return []string{"dist", "lib", "build"}
		}
		return []string{"dist"}
	}
}
