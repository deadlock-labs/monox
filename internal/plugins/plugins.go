// Package plugins provides a plugin system for monox.
package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"plugin"
	"strings"
	"sync"

	"github.com/deadlock-labs/monox/pkg/api"
)

// PluginType represents the type of plugin.
type PluginType string

const (
	// PluginTypeExecutor provides custom task execution.
	PluginTypeExecutor PluginType = "executor"
	// PluginTypeGenerator provides code generation.
	PluginTypeGenerator PluginType = "generator"
	// PluginTypeAnalyzer provides code analysis.
	PluginTypeAnalyzer PluginType = "analyzer"
	// PluginTypeCache provides custom caching.
	PluginTypeCache PluginType = "cache"
	// PluginTypeHook provides lifecycle hooks.
	PluginTypeHook PluginType = "hook"
)

// PluginManifest describes a plugin.
type PluginManifest struct {
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Description string         `json:"description"`
	Author      string         `json:"author"`
	Type        PluginType     `json:"type"`
	Entrypoint  string         `json:"entrypoint"`
	Config      map[string]any `json:"config"`
	Hooks       []string       `json:"hooks"`
}

// Plugin is the interface all plugins must implement.
type Plugin interface {
	Name() string
	Version() string
	Type() PluginType
	Initialize(config map[string]any) error
	Shutdown() error
}

// ExecutorPlugin executes tasks.
type ExecutorPlugin interface {
	Plugin
	CanExecute(target *api.TargetConfig) bool
	Execute(ctx context.Context, project *api.ProjectConfig, target *api.TargetConfig) error
}

// GeneratorPlugin generates code.
type GeneratorPlugin interface {
	Plugin
	Generators() []GeneratorSpec
	Generate(ctx context.Context, spec string, options map[string]any) error
}

// GeneratorSpec describes a generator.
type GeneratorSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Schema      any    `json:"schema"`
}

// AnalyzerPlugin analyzes code.
type AnalyzerPlugin interface {
	Plugin
	Analyze(ctx context.Context, project *api.ProjectConfig) (*AnalysisResult, error)
}

// AnalysisResult holds analysis results.
type AnalysisResult struct {
	Issues  []Issue        `json:"issues"`
	Metrics map[string]any `json:"metrics"`
}

// Issue represents an analysis issue.
type Issue struct {
	Severity string `json:"severity"`
	Message  string `json:"message"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Rule     string `json:"rule"`
}

// HookPlugin provides lifecycle hooks.
type HookPlugin interface {
	Plugin
	OnPreBuild(ctx context.Context, project *api.ProjectConfig) error
	OnPostBuild(ctx context.Context, project *api.ProjectConfig, success bool) error
	OnPreTest(ctx context.Context, project *api.ProjectConfig) error
	OnPostTest(ctx context.Context, project *api.ProjectConfig, success bool) error
}

// Registry manages loaded plugins.
type Registry struct {
	plugins    map[string]Plugin
	executors  []ExecutorPlugin
	generators []GeneratorPlugin
	analyzers  []AnalyzerPlugin
	hooks      []HookPlugin
	mu         sync.RWMutex
}

// NewRegistry creates a new plugin registry.
func NewRegistry() *Registry {
	return &Registry{
		plugins:    make(map[string]Plugin),
		executors:  []ExecutorPlugin{},
		generators: []GeneratorPlugin{},
		analyzers:  []AnalyzerPlugin{},
		hooks:      []HookPlugin{},
	}
}

// globalRegistry is the default plugin registry.
var globalRegistry = NewRegistry()

// Global returns the global plugin registry.
func Global() *Registry {
	return globalRegistry
}

// Load loads a plugin from the given path.
func (r *Registry) Load(path string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check for manifest
	manifestPath := filepath.Join(path, "plugin.json")
	if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
		// Try loading as Go plugin
		return r.loadGoPlugin(path)
	}

	// Load manifest
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("failed to read manifest: %w", err)
	}

	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("failed to parse manifest: %w", err)
	}

	// Load based on entrypoint type
	ext := filepath.Ext(manifest.Entrypoint)
	switch ext {
	case ".so":
		return r.loadGoPlugin(filepath.Join(path, manifest.Entrypoint))
	case ".js":
		return r.loadNodePlugin(path, &manifest)
	case ".py":
		return r.loadPythonPlugin(path, &manifest)
	default:
		return r.loadExecPlugin(path, &manifest)
	}
}

func (r *Registry) loadGoPlugin(path string) error {
	p, err := plugin.Open(path)
	if err != nil {
		return fmt.Errorf("failed to open plugin: %w", err)
	}

	// Look for the Plugin symbol
	sym, err := p.Lookup("Plugin")
	if err != nil {
		return fmt.Errorf("plugin missing 'Plugin' symbol: %w", err)
	}

	plug, ok := sym.(Plugin)
	if !ok {
		return fmt.Errorf("invalid plugin interface")
	}

	return r.register(plug)
}

func (r *Registry) loadNodePlugin(path string, manifest *PluginManifest) error {
	// Create a wrapper for Node.js plugins
	wrapper := &ExecPlugin{
		manifest: manifest,
		command:  "node",
		args:     []string{filepath.Join(path, manifest.Entrypoint)},
		workDir:  path,
	}
	return r.register(wrapper)
}

func (r *Registry) loadPythonPlugin(path string, manifest *PluginManifest) error {
	// Create a wrapper for Python plugins
	wrapper := &ExecPlugin{
		manifest: manifest,
		command:  "python3",
		args:     []string{filepath.Join(path, manifest.Entrypoint)},
		workDir:  path,
	}
	return r.register(wrapper)
}

func (r *Registry) loadExecPlugin(path string, manifest *PluginManifest) error {
	// Generic executable plugin
	entrypoint := filepath.Join(path, manifest.Entrypoint)
	wrapper := &ExecPlugin{
		manifest: manifest,
		command:  entrypoint,
		args:     []string{},
		workDir:  path,
	}
	return r.register(wrapper)
}

func (r *Registry) register(p Plugin) error {
	name := p.Name()
	if _, exists := r.plugins[name]; exists {
		return fmt.Errorf("plugin already registered: %s", name)
	}

	r.plugins[name] = p

	// Register by type
	switch p.Type() {
	case PluginTypeExecutor:
		if ep, ok := p.(ExecutorPlugin); ok {
			r.executors = append(r.executors, ep)
		}
	case PluginTypeGenerator:
		if gp, ok := p.(GeneratorPlugin); ok {
			r.generators = append(r.generators, gp)
		}
	case PluginTypeAnalyzer:
		if ap, ok := p.(AnalyzerPlugin); ok {
			r.analyzers = append(r.analyzers, ap)
		}
	case PluginTypeHook:
		if hp, ok := p.(HookPlugin); ok {
			r.hooks = append(r.hooks, hp)
		}
	}

	return nil
}

// Get returns a plugin by name.
func (r *Registry) Get(name string) (Plugin, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.plugins[name]
	return p, ok
}

// Executors returns all executor plugins.
func (r *Registry) Executors() []ExecutorPlugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.executors
}

// Generators returns all generator plugins.
func (r *Registry) Generators() []GeneratorPlugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.generators
}

// Analyzers returns all analyzer plugins.
func (r *Registry) Analyzers() []AnalyzerPlugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.analyzers
}

// Hooks returns all hook plugins.
func (r *Registry) Hooks() []HookPlugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.hooks
}

// LoadFromDirectory loads all plugins from a directory.
func (r *Registry) LoadFromDirectory(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		if err := r.Load(path); err != nil {
			// Log but don't fail on individual plugin errors
			fmt.Fprintf(os.Stderr, "Warning: failed to load plugin %s: %v\n", entry.Name(), err)
		}
	}

	return nil
}

// Initialize initializes all loaded plugins.
func (r *Registry) Initialize(globalConfig map[string]any) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for name, p := range r.plugins {
		config := make(map[string]any)
		if pluginConfig, ok := globalConfig[name].(map[string]any); ok {
			config = pluginConfig
		}

		if err := p.Initialize(config); err != nil {
			return fmt.Errorf("failed to initialize plugin %s: %w", name, err)
		}
	}

	return nil
}

// Shutdown shuts down all plugins.
func (r *Registry) Shutdown() error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var errs []error
	for name, p := range r.plugins {
		if err := p.Shutdown(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("shutdown errors: %v", errs)
	}
	return nil
}

// ExecPlugin wraps an external executable as a plugin.
type ExecPlugin struct {
	manifest *PluginManifest
	command  string
	args     []string
	workDir  string
	config   map[string]any
}

func (p *ExecPlugin) Name() string {
	return p.manifest.Name
}

func (p *ExecPlugin) Version() string {
	return p.manifest.Version
}

func (p *ExecPlugin) Type() PluginType {
	return p.manifest.Type
}

func (p *ExecPlugin) Initialize(config map[string]any) error {
	p.config = config
	return nil
}

func (p *ExecPlugin) Shutdown() error {
	return nil
}

// Call invokes the plugin with the given method and args.
func (p *ExecPlugin) Call(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	input := map[string]any{
		"method": method,
		"args":   args,
		"config": p.config,
	}

	inputJSON, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}

	callArgs := append(p.args, "--input", string(inputJSON))
	cmd := exec.CommandContext(ctx, p.command, callArgs...)
	cmd.Dir = p.workDir

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var result map[string]any
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// Loader provides plugin discovery and loading.
type Loader struct {
	searchPaths []string
	registry    *Registry
}

// NewLoader creates a new plugin loader.
func NewLoader(registry *Registry) *Loader {
	return &Loader{
		searchPaths: []string{},
		registry:    registry,
	}
}

// AddSearchPath adds a path to search for plugins.
func (l *Loader) AddSearchPath(path string) {
	l.searchPaths = append(l.searchPaths, path)
}

// Discover discovers and loads all plugins.
func (l *Loader) Discover() error {
	// Default search paths
	paths := append(l.searchPaths,
		"./plugins",
		"./.monox/plugins",
		filepath.Join(os.Getenv("HOME"), ".monox/plugins"),
	)

	for _, path := range paths {
		if err := l.registry.LoadFromDirectory(path); err != nil {
			return err
		}
	}

	return nil
}

// Install installs a plugin from a source.
func (l *Loader) Install(source string) error {
	// Handle different source types
	if strings.HasPrefix(source, "npm:") {
		return l.installFromNPM(strings.TrimPrefix(source, "npm:"))
	}
	if strings.HasPrefix(source, "pip:") {
		return l.installFromPIP(strings.TrimPrefix(source, "pip:"))
	}
	if strings.HasPrefix(source, "git:") {
		return l.installFromGit(strings.TrimPrefix(source, "git:"))
	}
	if strings.HasPrefix(source, "https://") || strings.HasPrefix(source, "http://") {
		return l.installFromURL(source)
	}

	return fmt.Errorf("unknown plugin source: %s", source)
}

func (l *Loader) installFromNPM(pkg string) error {
	pluginsDir := filepath.Join(".monox", "plugins", pkg)
	if err := os.MkdirAll(pluginsDir, 0755); err != nil {
		return err
	}

	cmd := exec.Command("npm", "install", pkg)
	cmd.Dir = pluginsDir
	return cmd.Run()
}

func (l *Loader) installFromPIP(pkg string) error {
	pluginsDir := filepath.Join(".monox", "plugins", pkg)
	if err := os.MkdirAll(pluginsDir, 0755); err != nil {
		return err
	}

	cmd := exec.Command("pip", "install", pkg, "-t", pluginsDir)
	return cmd.Run()
}

func (l *Loader) installFromGit(url string) error {
	name := filepath.Base(strings.TrimSuffix(url, ".git"))
	pluginsDir := filepath.Join(".monox", "plugins", name)

	cmd := exec.Command("git", "clone", url, pluginsDir)
	return cmd.Run()
}

func (l *Loader) installFromURL(url string) error {
	// Download and extract plugin
	return fmt.Errorf("URL installation not yet implemented")
}

// LanguagePluginRegistry manages language-specific plugins.
type LanguagePluginRegistry struct {
	plugins map[string]api.LanguagePlugin
	mu      sync.RWMutex
}

var defaultLanguageRegistry = &LanguagePluginRegistry{
	plugins: make(map[string]api.LanguagePlugin),
}

// DefaultRegistry returns the default language plugin registry.
var DefaultRegistry = defaultLanguageRegistry

// Register registers a language plugin.
func Register(plugin api.LanguagePlugin) {
	defaultLanguageRegistry.mu.Lock()
	defer defaultLanguageRegistry.mu.Unlock()
	defaultLanguageRegistry.plugins[plugin.Name()] = plugin
}

// DetectLanguage detects the language for a project path.
func (r *LanguagePluginRegistry) DetectLanguage(projectPath string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, plugin := range r.plugins {
		if plugin.DetectProject(projectPath) {
			return plugin.Name()
		}
	}
	return ""
}

// GetForProject returns the appropriate language plugin for a project.
func GetForProject(project *api.Project) (api.LanguagePlugin, bool) {
	defaultLanguageRegistry.mu.RLock()
	defer defaultLanguageRegistry.mu.RUnlock()

	// First check by language if specified
	if project.Language != "" {
		if p, ok := defaultLanguageRegistry.plugins[project.Language]; ok {
			return p, true
		}
	}

	// Fall back to detection
	for _, plugin := range defaultLanguageRegistry.plugins {
		if plugin.DetectProject(project.Path) {
			return plugin, true
		}
	}
	return nil, false
}

// List returns all registered language plugins.
func List() []api.LanguagePlugin {
	defaultLanguageRegistry.mu.RLock()
	defer defaultLanguageRegistry.mu.RUnlock()

	result := make([]api.LanguagePlugin, 0, len(defaultLanguageRegistry.plugins))
	for _, plugin := range defaultLanguageRegistry.plugins {
		result = append(result, plugin)
	}
	return result
}

// Get returns a language plugin by name.
func (r *LanguagePluginRegistry) Get(name string) (api.LanguagePlugin, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.plugins[name]
	return p, ok
}
