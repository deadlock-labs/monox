// Package boundaries provides module boundary enforcement for monox.
package boundaries

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/deadlock-labs/monox/pkg/api"
)

// Rule defines a boundary rule.
type Rule struct {
	// SourceTag is the tag that this rule applies to
	SourceTag string `json:"sourceTag" yaml:"sourceTag"`

	// AllowedTags are tags that can be depended on
	AllowedTags []string `json:"allowedTags" yaml:"allowedTags"`

	// DisallowedTags are tags that cannot be depended on
	DisallowedTags []string `json:"disallowedTags" yaml:"disallowedTags"`

	// AllowCircular allows circular dependencies
	AllowCircular bool `json:"allowCircular" yaml:"allowCircular"`

	// NotDependOnLibsWithTags disallows depending on libs with these tags
	NotDependOnLibsWithTags []string `json:"notDependOnLibsWithTags" yaml:"notDependOnLibsWithTags"`

	// OnlyDependOnLibsWithTags only allows depending on libs with these tags
	OnlyDependOnLibsWithTags []string `json:"onlyDependOnLibsWithTags" yaml:"onlyDependOnLibsWithTags"`
}

// Violation represents a boundary violation.
type Violation struct {
	Project    string `json:"project"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Column     int    `json:"column"`
	Message    string `json:"message"`
	Rule       string `json:"rule"`
	Dependency string `json:"dependency"`
	Severity   string `json:"severity"`
}

// Config holds boundary checking configuration.
type Config struct {
	Rules []Rule `json:"rules" yaml:"rules"`
}

// DefaultConfig returns sensible default boundary configuration.
func DefaultConfig() *Config {
	return &Config{
		Rules: DefaultRules(),
	}
}

// Checker checks module boundaries.
type Checker struct {
	config        *Config
	projects      map[string]*api.Project
	projectByPath map[string]*api.Project
	workspaceRoot string
}

// NewChecker creates a new boundary checker.
func NewChecker(config *Config, projects map[string]*api.Project, workspaceRoot string) *Checker {
	projectByPath := make(map[string]*api.Project)

	for _, p := range projects {
		projectByPath[p.Path] = p
	}

	if config == nil {
		config = DefaultConfig()
	}

	return &Checker{
		config:        config,
		projects:      projects,
		projectByPath: projectByPath,
		workspaceRoot: workspaceRoot,
	}
}

// Check checks all projects for boundary violations.
func (c *Checker) Check() ([]Violation, error) {
	var violations []Violation

	for _, project := range c.projects {
		projectViolations, err := c.checkProject(project)
		if err != nil {
			return nil, fmt.Errorf("error checking project %s: %w", project.Name, err)
		}
		violations = append(violations, projectViolations...)
	}

	return violations, nil
}

// CheckProject checks a single project for boundary violations.
func (c *Checker) checkProject(project *api.Project) ([]Violation, error) {
	var violations []Violation

	projectPath := filepath.Join(c.workspaceRoot, project.Path)

	// Find all source files
	err := filepath.Walk(projectPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if info.IsDir() {
			return nil
		}

		ext := filepath.Ext(path)
		if ext == ".go" {
			fileViolations, err := c.checkGoFile(project, path)
			if err != nil {
				return nil
			}
			violations = append(violations, fileViolations...)
		} else if ext == ".py" {
			fileViolations, err := c.checkPythonFile(project, path)
			if err != nil {
				return nil
			}
			violations = append(violations, fileViolations...)
		}

		return nil
	})

	return violations, err
}

func (c *Checker) checkGoFile(project *api.Project, filePath string) ([]Violation, error) {
	var violations []Violation

	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}

	for _, imp := range node.Imports {
		importPath := strings.Trim(imp.Path.Value, `"`)

		// Check if this import is from another project in the workspace
		depProject := c.findProjectByImport(importPath)
		if depProject == nil {
			continue
		}

		// Check boundary rules
		for _, rule := range c.config.Rules {
			if !c.projectMatchesTag(project, rule.SourceTag) {
				continue
			}

			violation := c.checkRule(project, depProject, &rule, filePath, fset.Position(imp.Pos()).Line)
			if violation != nil {
				violations = append(violations, *violation)
			}
		}
	}

	return violations, nil
}

func (c *Checker) checkPythonFile(project *api.Project, filePath string) ([]Violation, error) {
	var violations []Violation

	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(content), "\n")
	for lineNum, line := range lines {
		line = strings.TrimSpace(line)

		var importModule string
		if strings.HasPrefix(line, "from ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				importModule = parts[1]
			}
		} else if strings.HasPrefix(line, "import ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				importModule = strings.Split(parts[1], ",")[0]
			}
		}

		if importModule == "" {
			continue
		}

		depProject := c.findProjectByPythonImport(importModule)
		if depProject == nil {
			continue
		}

		for _, rule := range c.config.Rules {
			if !c.projectMatchesTag(project, rule.SourceTag) {
				continue
			}

			violation := c.checkRule(project, depProject, &rule, filePath, lineNum+1)
			if violation != nil {
				violations = append(violations, *violation)
			}
		}
	}

	return violations, nil
}

func (c *Checker) findProjectByImport(importPath string) *api.Project {
	for _, project := range c.projects {
		if strings.Contains(importPath, project.Name) {
			return project
		}
	}
	return nil
}

func (c *Checker) findProjectByPythonImport(module string) *api.Project {
	parts := strings.Split(module, ".")
	for _, project := range c.projects {
		for _, part := range parts {
			if part == project.Name {
				return project
			}
		}
	}
	return nil
}

func (c *Checker) projectMatchesTag(project *api.Project, tag string) bool {
	if tag == "*" {
		return true
	}
	for _, t := range project.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

func (c *Checker) checkRule(source, dep *api.Project, rule *Rule, filePath string, line int) *Violation {
	// Check disallowed tags
	for _, disallowed := range rule.DisallowedTags {
		if c.projectMatchesTag(dep, disallowed) {
			return &Violation{
				Project:    source.Name,
				File:       filePath,
				Line:       line,
				Message:    fmt.Sprintf("Project '%s' cannot depend on '%s' (tag '%s' is disallowed)", source.Name, dep.Name, disallowed),
				Rule:       fmt.Sprintf("disallowedTags: %s", disallowed),
				Dependency: dep.Name,
				Severity:   "error",
			}
		}
	}

	// Check allowed tags (if specified, only these are allowed)
	if len(rule.AllowedTags) > 0 {
		allowed := false
		for _, allowedTag := range rule.AllowedTags {
			if c.projectMatchesTag(dep, allowedTag) {
				allowed = true
				break
			}
		}
		if !allowed {
			return &Violation{
				Project:    source.Name,
				File:       filePath,
				Line:       line,
				Message:    fmt.Sprintf("Project '%s' can only depend on projects with tags %v", source.Name, rule.AllowedTags),
				Rule:       fmt.Sprintf("allowedTags: %v", rule.AllowedTags),
				Dependency: dep.Name,
				Severity:   "error",
			}
		}
	}

	return nil
}

// DefaultRules returns sensible default boundary rules.
func DefaultRules() []Rule {
	return []Rule{
		{
			SourceTag:      "app",
			DisallowedTags: []string{"e2e"},
		},
		{
			SourceTag:      "lib",
			DisallowedTags: []string{"app", "e2e"},
		},
		{
			SourceTag:   "e2e",
			AllowedTags: []string{"*"},
		},
	}
}

// Ensure ast import is used
var _ = ast.Package{}
