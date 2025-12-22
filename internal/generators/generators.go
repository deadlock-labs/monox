// Package generators provides code generation for monox.
package generators

import (
	"fmt"
)

// Config holds configuration for code generation.
type Config struct {
	Name          string
	Path          string
	FullPath      string
	WorkspaceRoot string
	Language      string
	ProjectType   string
	Tags          []string
	DryRun        bool
	// Additional options for JS frameworks
	Style      string // css, scss, tailwind, styled-components, emotion
	Routing    bool
	TypeScript bool
	ESLint     bool
	Standalone bool   // Angular standalone components
	SSR        bool   // Next.js SSR
	AppRouter  bool   // Next.js App Router
	Bundler    string // vite, webpack
	UnitTest   string // jest, vitest
	E2ETest    string // cypress, playwright
	Prefix     string // Angular component prefix
	SrcDir     bool   // Use src directory
}

// Generator is the interface for code generators.
type Generator interface {
	Generate(config Config) ([]string, error)
}

var registry = make(map[string]Generator)

// Register adds a generator to the registry.
func Register(language, projectType string, gen Generator) {
	key := fmt.Sprintf("%s:%s", language, projectType)
	registry[key] = gen
}

// Get returns a generator by language and project type.
func Get(language, projectType string) (Generator, error) {
	key := fmt.Sprintf("%s:%s", language, projectType)
	gen, ok := registry[key]
	if !ok {
		switch projectType {
		case "application":
			return Get(language, "app")
		case "library":
			return Get(language, "lib")
		}
		return nil, fmt.Errorf("unknown generator %q. Available: %s", key, availableGenerators())
	}
	return gen, nil
}

// List returns all available generators.
func List() []string {
	result := make([]string, 0, len(registry))
	for key := range registry {
		result = append(result, key)
	}
	return result
}

func availableGenerators() string {
	return "go:app, go:lib, python:app, python:lib, react:app, react:lib, angular:app, angular:lib, next:app"
}

func init() {
	// Go generators
	Register("go", "app", &GoAppGenerator{})
	Register("go", "lib", &GoLibGenerator{})

	// Python generators
	Register("python", "app", &PythonAppGenerator{})
	Register("python", "lib", &PythonLibGenerator{})
	Register("py", "app", &PythonAppGenerator{})
	Register("py", "lib", &PythonLibGenerator{})

	// React generators
	Register("react", "app", &ReactAppGenerator{})
	Register("react", "lib", &ReactLibGenerator{})

	// Angular generators
	Register("angular", "app", &AngularAppGenerator{})
	Register("angular", "lib", &AngularLibGenerator{})
	Register("ng", "app", &AngularAppGenerator{})
	Register("ng", "lib", &AngularLibGenerator{})

	// Next.js generators
	Register("next", "app", &NextAppGenerator{})
	Register("nextjs", "app", &NextAppGenerator{})
}
