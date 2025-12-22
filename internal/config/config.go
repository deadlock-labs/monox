// Package config handles loading and validation of monox configuration files.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/deadlock-labs/monox/pkg/api"
	"gopkg.in/yaml.v3"
)

const (
	// ConfigFileName is the name of the workspace config file
	ConfigFileName = "monox.yaml"

	// ProjectConfigFileName is the name of per-project config files
	ProjectConfigFileName = "project.yaml"

	// DefaultCacheDir is the default local cache directory
	DefaultCacheDir = ".monox/cache"

	// CurrentConfigVersion is the current config schema version
	CurrentConfigVersion = 1
)

// Loader handles loading configuration from files.
type Loader struct {
	workspaceRoot string
}

// NewLoader creates a new config loader.
func NewLoader(workspaceRoot string) *Loader {
	return &Loader{
		workspaceRoot: workspaceRoot,
	}
}

// LoadWorkspaceConfig loads the workspace configuration from monox.yaml.
func (l *Loader) LoadWorkspaceConfig() (*api.WorkspaceConfig, error) {
	configPath := filepath.Join(l.workspaceRoot, ConfigFileName)

	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			// Return default config if no config file exists
			return l.defaultWorkspaceConfig(), nil
		}
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Expand environment variables
	expandedData := expandEnvVars(string(data))

	var config api.WorkspaceConfig
	if err := yaml.Unmarshal([]byte(expandedData), &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Apply defaults
	l.applyDefaults(&config)

	// Validate configuration
	if err := l.validateConfig(&config); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &config, nil
}

// LoadProjectConfig loads a project-specific configuration.
func (l *Loader) LoadProjectConfig(projectPath string) (*api.ProjectConfig, error) {
	configPath := filepath.Join(l.workspaceRoot, projectPath, ProjectConfigFileName)

	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // No project config is fine
		}
		return nil, fmt.Errorf("failed to read project config: %w", err)
	}

	// Expand environment variables
	expandedData := expandEnvVars(string(data))

	var config api.ProjectConfig
	if err := yaml.Unmarshal([]byte(expandedData), &config); err != nil {
		return nil, fmt.Errorf("failed to parse project config: %w", err)
	}

	return &config, nil
}

// FindWorkspaceRoot searches for the workspace root directory.
// It walks up the directory tree looking for monox.yaml.
func FindWorkspaceRoot(startDir string) (string, error) {
	dir := startDir
	for {
		configPath := filepath.Join(dir, ConfigFileName)
		if _, err := os.Stat(configPath); err == nil {
			return dir, nil
		}

		// Check for common monorepo markers as fallback
		markers := []string{".git", "go.work", "pnpm-workspace.yaml", "lerna.json"}
		for _, marker := range markers {
			markerPath := filepath.Join(dir, marker)
			if _, err := os.Stat(markerPath); err == nil {
				return dir, nil
			}
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			// Reached filesystem root
			return "", fmt.Errorf("could not find workspace root (no %s found)", ConfigFileName)
		}
		dir = parent
	}
}

// defaultWorkspaceConfig returns the default configuration.
func (l *Loader) defaultWorkspaceConfig() *api.WorkspaceConfig {
	return &api.WorkspaceConfig{
		Version: CurrentConfigVersion,
		Cache: api.CacheConfig{
			Enabled: true,
			Local: api.LocalCacheConfig{
				Enabled: true,
				Path:    DefaultCacheDir,
			},
		},
		Tasks:          make(map[string]api.Task),
		TargetDefaults: make(map[string]api.Task),
		GlobalInputs: []string{
			"monox.yaml",
		},
		Parallel: 0, // Auto-detect
	}
}

// applyDefaults applies default values to the configuration.
func (l *Loader) applyDefaults(config *api.WorkspaceConfig) {
	if config.Version == 0 {
		config.Version = CurrentConfigVersion
	}

	if config.Cache.Local.Path == "" {
		config.Cache.Local.Path = DefaultCacheDir
	}

	if config.Tasks == nil {
		config.Tasks = make(map[string]api.Task)
	}

	if config.TargetDefaults == nil {
		config.TargetDefaults = make(map[string]api.Task)
	}

	// Apply sensible target defaults if not specified
	l.applyTargetDefaults(config)
}

// applyTargetDefaults sets up common task defaults.
func (l *Loader) applyTargetDefaults(config *api.WorkspaceConfig) {
	// Default build task configuration
	if _, ok := config.TargetDefaults["build"]; !ok {
		config.TargetDefaults["build"] = api.Task{
			DependsOn: []string{"^build"}, // Build dependencies first
			Cache:     true,
		}
	}

	// Default test task configuration
	if _, ok := config.TargetDefaults["test"]; !ok {
		config.TargetDefaults["test"] = api.Task{
			DependsOn: []string{"build"}, // Build before testing
			Cache:     true,
		}
	}

	// Default lint task configuration
	if _, ok := config.TargetDefaults["lint"]; !ok {
		config.TargetDefaults["lint"] = api.Task{
			Cache: true,
		}
	}
}

// validateConfig validates the configuration.
func (l *Loader) validateConfig(config *api.WorkspaceConfig) error {
	if config.Version > CurrentConfigVersion {
		return fmt.Errorf("config version %d is not supported (max: %d)", config.Version, CurrentConfigVersion)
	}

	// Validate remote cache configuration
	if config.Cache.Remote != nil {
		if err := l.validateRemoteCacheConfig(config.Cache.Remote); err != nil {
			return fmt.Errorf("invalid remote cache config: %w", err)
		}
	}

	// Validate task configurations
	for name, task := range config.Tasks {
		if err := l.validateTask(name, task); err != nil {
			return fmt.Errorf("invalid task '%s': %w", name, err)
		}
	}

	return nil
}

// validateRemoteCacheConfig validates remote cache configuration.
func (l *Loader) validateRemoteCacheConfig(config *api.RemoteCacheConfig) error {
	switch config.Type {
	case "s3":
		if config.Bucket == "" {
			return fmt.Errorf("s3 cache requires 'bucket' to be set")
		}
		if config.Region == "" {
			return fmt.Errorf("s3 cache requires 'region' to be set")
		}
	case "gcs":
		if config.Bucket == "" {
			return fmt.Errorf("gcs cache requires 'bucket' to be set")
		}
	case "http":
		if config.URL == "" {
			return fmt.Errorf("http cache requires 'url' to be set")
		}
	case "":
		return fmt.Errorf("remote cache 'type' must be specified (s3, gcs, or http)")
	default:
		return fmt.Errorf("unknown remote cache type: %s", config.Type)
	}
	return nil
}

// validateTask validates a task configuration.
func (l *Loader) validateTask(name string, task api.Task) error {
	// Validate dependsOn syntax
	for _, dep := range task.DependsOn {
		if !isValidDependsOn(dep) {
			return fmt.Errorf("invalid dependsOn value: %s", dep)
		}
	}

	// Validate glob patterns
	for _, pattern := range task.Inputs {
		if !isValidGlobPattern(pattern) {
			return fmt.Errorf("invalid input pattern: %s", pattern)
		}
	}

	for _, pattern := range task.Outputs {
		if !isValidGlobPattern(pattern) {
			return fmt.Errorf("invalid output pattern: %s", pattern)
		}
	}

	return nil
}

// isValidDependsOn checks if a dependsOn value is valid.
// Valid formats: "taskName", "^taskName" (dependency's task), "projectName:taskName"
func isValidDependsOn(dep string) bool {
	// Remove leading ^ if present
	dep = strings.TrimPrefix(dep, "^")

	// Check for project:task format
	if strings.Contains(dep, ":") {
		parts := strings.SplitN(dep, ":", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return false
		}
	}

	return dep != ""
}

// isValidGlobPattern checks if a glob pattern is syntactically valid.
func isValidGlobPattern(pattern string) bool {
	// Basic validation - could be more comprehensive
	if pattern == "" {
		return false
	}
	// Check for unbalanced brackets
	brackets := 0
	for _, c := range pattern {
		if c == '[' {
			brackets++
		} else if c == ']' {
			brackets--
		}
		if brackets < 0 {
			return false
		}
	}
	return brackets == 0
}

// expandEnvVars expands environment variables in the format ${VAR} or $VAR.
func expandEnvVars(s string) string {
	// Match ${VAR} or ${VAR:-default}
	re := regexp.MustCompile(`\$\{([a-zA-Z_][a-zA-Z0-9_]*)(?::-([^}]*))?\}`)
	result := re.ReplaceAllStringFunc(s, func(match string) string {
		groups := re.FindStringSubmatch(match)
		varName := groups[1]
		defaultVal := groups[2]

		if value := os.Getenv(varName); value != "" {
			return value
		}
		return defaultVal
	})

	// Also handle simple $VAR format
	re2 := regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z0-9_]*)`)
	result = re2.ReplaceAllStringFunc(result, func(match string) string {
		varName := strings.TrimPrefix(match, "$")
		return os.Getenv(varName)
	})

	return result
}

// WriteDefaultConfig writes a default monox.yaml to the workspace root.
func WriteDefaultConfig(workspaceRoot string) error {
	config := &api.WorkspaceConfig{
		Version: CurrentConfigVersion,
		Name:    filepath.Base(workspaceRoot),
		Cache: api.CacheConfig{
			Enabled: true,
			Local: api.LocalCacheConfig{
				Enabled: true,
				Path:    DefaultCacheDir,
			},
		},
		TargetDefaults: map[string]api.Task{
			"build": {
				DependsOn: []string{"^build"},
				Cache:     true,
			},
			"test": {
				DependsOn: []string{"build"},
				Cache:     true,
			},
			"lint": {
				Cache: true,
			},
		},
		GlobalInputs: []string{
			"monox.yaml",
		},
	}

	data, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	// Add header comment
	header := `# monox - Polyglot Monorepo Management Tool
# Documentation: https://github.com/deadlock-labs/monox

`
	content := header + string(data)

	configPath := filepath.Join(workspaceRoot, ConfigFileName)
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// Load is a convenience function that loads workspace configuration from a root path.
func Load(workspaceRoot string) (*api.WorkspaceConfig, error) {
	loader := NewLoader(workspaceRoot)
	return loader.LoadWorkspaceConfig()
}

// Save saves a workspace configuration to the given root path.
func Save(workspaceRoot string, config *api.WorkspaceConfig) error {
	data, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	// Add header comment
	header := `# monox - Polyglot Monorepo Management Tool
# Documentation: https://github.com/deadlock-labs/monox

`
	content := header + string(data)

	configPath := filepath.Join(workspaceRoot, ConfigFileName)
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}
