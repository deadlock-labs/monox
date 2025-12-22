// Package generators provides Go code generators.
package generators

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GoAppGenerator generates Go applications.
type GoAppGenerator struct{}

// Generate creates a Go application.
func (g *GoAppGenerator) Generate(config Config) ([]string, error) {
	files := []string{}
	moduleName := inferModuleName(config)

	templates := map[string]string{
		"go.mod": fmt.Sprintf(`module %s

go 1.22
`, moduleName),

		"main.go": fmt.Sprintf(`// Package main is the entry point for %s.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println("Hello from %s!")
	if len(os.Args) > 1 {
		fmt.Printf("Arguments: %%v\n", os.Args[1:])
	}
}
`, config.Name, config.Name),

		"main_test.go": `package main

import "testing"

func TestMain(t *testing.T) {
	// Add your tests here
}
`,

		"README.md": fmt.Sprintf(`# %s

A Go application.

## Build

%sbash
go build -o %s .
%s

## Run

%sbash
./%s
%s

## Test

%sbash
go test ./...
%s
`, config.Name, "```", config.Name, "```", "```", config.Name, "```", "```", "```"),

		"project.yaml": fmt.Sprintf(`name: %s
type: application
tags: [%s]

tasks:
  build:
    command: go
    args: [build, -o, %s, .]
    inputs: ["**/*.go", go.mod, go.sum]
    outputs: [%s]
    cache: true
  test:
    command: go
    args: [test, ./...]
    inputs: ["**/*.go"]
    cache: true
  lint:
    command: go
    args: [vet, ./...]
    cache: true
`, config.Name, strings.Join(config.Tags, ", "), config.Name, config.Name),
	}

	if config.DryRun {
		for name := range templates {
			files = append(files, filepath.Join(config.FullPath, name))
		}
		return files, nil
	}

	if err := os.MkdirAll(config.FullPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %w", err)
	}

	for name, content := range templates {
		filePath := filepath.Join(config.FullPath, name)
		if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
			return nil, fmt.Errorf("failed to create %s: %w", name, err)
		}
		files = append(files, filePath)
	}

	return files, nil
}

// GoLibGenerator generates Go libraries.
type GoLibGenerator struct{}

// Generate creates a Go library.
func (g *GoLibGenerator) Generate(config Config) ([]string, error) {
	files := []string{}
	moduleName := inferModuleName(config)
	packageName := toPackageName(config.Name)

	templates := map[string]string{
		"go.mod": fmt.Sprintf(`module %s

go 1.22
`, moduleName),

		fmt.Sprintf("%s.go", packageName): fmt.Sprintf(`// Package %s provides utilities.
package %s

// Hello returns a greeting message.
func Hello(name string) string {
	if name == "" {
		name = "World"
	}
	return "Hello, " + name + "!"
}

// Add returns the sum of two integers.
func Add(a, b int) int {
	return a + b
}
`, packageName, packageName),

		fmt.Sprintf("%s_test.go", packageName): fmt.Sprintf(`package %s

import "testing"

func TestHello(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"", "Hello, World!"},
		{"Go", "Hello, Go!"},
	}
	for _, tt := range tests {
		got := Hello(tt.name)
		if got != tt.want {
			t.Errorf("Hello(%%q) = %%q; want %%q", tt.name, got, tt.want)
		}
	}
}

func TestAdd(t *testing.T) {
	if got := Add(2, 3); got != 5 {
		t.Errorf("Add(2, 3) = %%d; want 5", got)
	}
}
`, packageName),

		"README.md": fmt.Sprintf(`# %s

A Go library.

## Installation

%sbash
go get %s
%s

## Usage

%sgo
import "%s"

func main() {
    msg := %s.Hello("World")
    sum := %s.Add(1, 2)
}
%s

## Test

%sbash
go test ./...
%s
`, config.Name, "```", moduleName, "```", "```", moduleName, packageName, packageName, "```", "```", "```"),

		"project.yaml": fmt.Sprintf(`name: %s
type: library
tags: [%s]

tasks:
  build:
    command: go
    args: [build, ./...]
    inputs: ["**/*.go", go.mod]
    cache: true
  test:
    command: go
    args: [test, ./...]
    inputs: ["**/*.go"]
    cache: true
  lint:
    command: go
    args: [vet, ./...]
    cache: true
`, config.Name, strings.Join(config.Tags, ", ")),
	}

	if config.DryRun {
		for name := range templates {
			files = append(files, filepath.Join(config.FullPath, name))
		}
		return files, nil
	}

	if err := os.MkdirAll(config.FullPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %w", err)
	}

	for name, content := range templates {
		filePath := filepath.Join(config.FullPath, name)
		if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
			return nil, fmt.Errorf("failed to create %s: %w", name, err)
		}
		files = append(files, filePath)
	}

	return files, nil
}

func inferModuleName(config Config) string {
	workspaceMod := filepath.Join(config.WorkspaceRoot, "go.mod")
	if data, err := os.ReadFile(workspaceMod); err == nil {
		lines := strings.Split(string(data), "\n")
		for _, line := range lines {
			if strings.HasPrefix(line, "module ") {
				baseModule := strings.TrimPrefix(line, "module ")
				baseModule = strings.TrimSpace(baseModule)
				return baseModule + "/" + config.Path
			}
		}
	}
	return config.Path
}

func toPackageName(name string) string {
	name = strings.ReplaceAll(name, "-", "_")
	result := strings.Builder{}
	for _, c := range name {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			result.WriteRune(c)
		}
	}
	return result.String()
}
