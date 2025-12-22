// Package workspace provides workspace discovery and management for monox.
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/deadlock-labs/monox/internal/config"
	"github.com/deadlock-labs/monox/internal/plugins"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/rs/zerolog/log"
)

// Workspace represents a monox workspace.
type Workspace struct {
	Root     string
	Config   *api.WorkspaceConfig
	Projects map[string]*api.Project
}

// Discover finds and loads a workspace from the given path.
func Discover(startPath string) (*Workspace, error) {
	root, err := findWorkspaceRoot(startPath)
	if err != nil {
		return nil, err
	}

	cfg, err := config.Load(root)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	ws := &Workspace{
		Root:     root,
		Config:   cfg,
		Projects: make(map[string]*api.Project),
	}

	if err := ws.discoverProjects(); err != nil {
		return nil, fmt.Errorf("failed to discover projects: %w", err)
	}

	return ws, nil
}

// mapToSliceTasks converts a map of tasks to a slice.
func mapToSliceTasks(m map[string]api.Task) []api.Task {
	if m == nil {
		return nil
	}
	tasks := make([]api.Task, 0, len(m))
	for name, task := range m {
		task.Name = name
		tasks = append(tasks, task)
	}
	return tasks
}

// findWorkspaceRoot searches up from startPath for monox.yaml.
func findWorkspaceRoot(startPath string) (string, error) {
	absPath, err := filepath.Abs(startPath)
	if err != nil {
		return "", err
	}

	current := absPath
	for {
		configPath := filepath.Join(current, "monox.yaml")
		if _, err := os.Stat(configPath); err == nil {
			return current, nil
		}

		configPath = filepath.Join(current, "monox.yml")
		if _, err := os.Stat(configPath); err == nil {
			return current, nil
		}

		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("no monox.yaml found in %s or any parent directory", startPath)
		}
		current = parent
	}
}

// discoverProjects finds all projects in the workspace.
func (w *Workspace) discoverProjects() error {
	for _, p := range w.Config.Projects {
		project := &api.Project{
			Name:         p.Name,
			Path:         p.Path,
			Language:     p.Language,
			Tags:         p.Tags,
			Dependencies: p.Dependencies,
			Tasks:        mapToSliceTasks(p.Tasks),
			Metadata:     p.Metadata,
		}

		if project.Language == "" {
			project.Language = plugins.DefaultRegistry.DetectLanguage(filepath.Join(w.Root, project.Path))
		}

		if plugin, ok := plugins.GetForProject(project); ok {
			if len(project.Tasks) == 0 {
				project.Tasks = plugin.GetDefaultTasks(project)
			}
		}

		w.Projects[project.Name] = project
	}

	if len(w.Config.Projects) == 0 {
		if err := w.autoDiscoverProjects(); err != nil {
			log.Warn().Err(err).Msg("Auto-discovery failed")
		}
	}

	return nil
}

// autoDiscoverProjects automatically finds projects using plugins.
func (w *Workspace) autoDiscoverProjects() error {
	includePatterns := w.Config.Discovery.Include
	if len(includePatterns) == 0 {
		includePatterns = []string{"*", "packages/*", "apps/*", "libs/*", "services/*"}
	}

	excludePatterns := w.Config.Discovery.Exclude
	if len(excludePatterns) == 0 {
		excludePatterns = []string{"node_modules", ".git", "vendor", "__pycache__", ".venv", "venv"}
	}

	for _, pattern := range includePatterns {
		matches, err := filepath.Glob(filepath.Join(w.Root, pattern))
		if err != nil {
			continue
		}

		for _, match := range matches {
			info, err := os.Stat(match)
			if err != nil || !info.IsDir() {
				continue
			}

			relPath, _ := filepath.Rel(w.Root, match)
			if shouldExclude(relPath, excludePatterns) {
				continue
			}

			for _, plugin := range plugins.List() {
				if plugin.DetectProject(match) {
					project, err := plugin.InferProjectConfig(match, w.Root)
					if err != nil {
						log.Debug().Err(err).Str("path", match).Msg("Failed to infer project config")
						continue
					}

					if _, exists := w.Projects[project.Name]; !exists {
						w.Projects[project.Name] = project
						log.Debug().Str("name", project.Name).Str("path", project.Path).Str("language", project.Language).Msg("Discovered project")
					}
					break
				}
			}
		}
	}

	return nil
}

// shouldExclude checks if a path should be excluded.
func shouldExclude(path string, patterns []string) bool {
	for _, pattern := range patterns {
		if strings.Contains(path, pattern) {
			return true
		}
		if matched, _ := filepath.Match(pattern, filepath.Base(path)); matched {
			return true
		}
	}
	return false
}

// GetProject returns a project by name.
func (w *Workspace) GetProject(name string) (*api.Project, bool) {
	p, ok := w.Projects[name]
	return p, ok
}

// GetProjectByPath returns a project by path.
func (w *Workspace) GetProjectByPath(path string) (*api.Project, bool) {
	for _, p := range w.Projects {
		if p.Path == path {
			return p, true
		}
	}
	return nil, false
}

// ListProjects returns all projects.
func (w *Workspace) ListProjects() []*api.Project {
	projects := make([]*api.Project, 0, len(w.Projects))
	for _, p := range w.Projects {
		projects = append(projects, p)
	}
	return projects
}

// GetProjectsByTag returns projects matching a tag.
func (w *Workspace) GetProjectsByTag(tag string) []*api.Project {
	var projects []*api.Project
	for _, p := range w.Projects {
		for _, t := range p.Tags {
			if t == tag {
				projects = append(projects, p)
				break
			}
		}
	}
	return projects
}

// GetProjectsByLanguage returns projects with a specific language.
func (w *Workspace) GetProjectsByLanguage(language string) []*api.Project {
	var projects []*api.Project
	for _, p := range w.Projects {
		if p.Language == language {
			projects = append(projects, p)
		}
	}
	return projects
}

// Validate validates the workspace configuration.
func (w *Workspace) Validate() []error {
	var errs []error

	projectNames := make(map[string]bool)
	for _, p := range w.Projects {
		if projectNames[p.Name] {
			errs = append(errs, fmt.Errorf("duplicate project name: %s", p.Name))
		}
		projectNames[p.Name] = true

		projectPath := filepath.Join(w.Root, p.Path)
		if _, err := os.Stat(projectPath); os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("project path does not exist: %s", p.Path))
		}

		for _, dep := range p.Dependencies {
			if dep.Type == "internal" && !projectNames[dep.Name] {
				if _, ok := w.Projects[dep.Name]; !ok {
					errs = append(errs, fmt.Errorf("project %s depends on unknown project %s", p.Name, dep.Name))
				}
			}
		}

		if plugin, ok := plugins.GetForProject(p); ok {
			pluginErrs := plugin.ValidateProject(p, w.Root)
			errs = append(errs, pluginErrs...)
		}
	}

	return errs
}

// Init initializes a new workspace.
func Init(path string, name string) error {
	configPath := filepath.Join(path, "monox.yaml")
	if _, err := os.Stat(configPath); err == nil {
		return fmt.Errorf("monox.yaml already exists")
	}

	if name == "" {
		name = filepath.Base(path)
	}

	cfg := &api.WorkspaceConfig{
		Name:    name,
		Version: 1,
		Cache: api.CacheConfig{
			Local: api.LocalCacheConfig{
				Enabled: true,
				Path:    ".monox/cache",
			},
		},
		Discovery: api.DiscoveryConfig{
			Include: []string{"*", "packages/*", "apps/*", "libs/*"},
			Exclude: []string{"node_modules", ".git", "vendor"},
		},
	}

	return config.Save(path, cfg)
}
