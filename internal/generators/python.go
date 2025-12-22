// Package generators provides Python code generators.
package generators

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PythonAppGenerator generates Python applications.
type PythonAppGenerator struct{}

// Generate creates a Python application.
func (g *PythonAppGenerator) Generate(config Config) ([]string, error) {
	files := []string{}
	packageName := toPythonPackageName(config.Name)

	templates := map[string]string{
		"pyproject.toml": fmt.Sprintf(`[build-system]
requires = ["setuptools>=61.0", "wheel"]
build-backend = "setuptools.build_meta"

[project]
name = "%s"
version = "0.1.0"
description = "A Python application"
readme = "README.md"
requires-python = ">=3.9"
dependencies = []

[project.optional-dependencies]
dev = ["pytest>=7.0", "pytest-cov>=4.0", "black>=23.0", "ruff>=0.1.0"]

[project.scripts]
%s = "%s.main:main"

[tool.pytest.ini_options]
testpaths = ["tests"]

[tool.black]
line-length = 88

[tool.ruff]
line-length = 88
select = ["E", "F", "I", "N", "W"]
`, config.Name, config.Name, packageName),

		fmt.Sprintf("%s/__init__.py", packageName): fmt.Sprintf(`"""%s - A Python application."""

__version__ = "0.1.0"
`, config.Name),

		fmt.Sprintf("%s/main.py", packageName): fmt.Sprintf(`"""Main entry point for %s."""

import sys


def main() -> int:
    """Main function."""
    print("Hello from %s!")
    if len(sys.argv) > 1:
        print(f"Arguments: {sys.argv[1:]}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
`, config.Name, config.Name),

		"tests/__init__.py": `"""Test package."""
`,

		"tests/test_main.py": fmt.Sprintf(`"""Tests for %s."""

from %s.main import main


def test_main(capsys):
    """Test main function."""
    result = main()
    assert result == 0
    captured = capsys.readouterr()
    assert "Hello from %s!" in captured.out
`, config.Name, packageName, config.Name),

		"README.md": fmt.Sprintf(`# %s

A Python application.

## Installation

%sbash
pip install -e ".[dev]"
%s

## Run

%sbash
%s
# or
python -m %s.main
%s

## Test

%sbash
pytest
%s
`, config.Name, "```", "```", "```", config.Name, packageName, "```", "```", "```"),

		"project.yaml": fmt.Sprintf(`name: %s
type: application
tags: [%s]

tasks:
  install:
    command: pip
    args: [install, -e, ".[dev]"]
    cache: false
  build:
    command: python
    args: [-m, build]
    inputs: ["**/*.py", pyproject.toml]
    outputs: [dist/]
    cache: true
  test:
    command: pytest
    args: [-v]
    inputs: ["**/*.py"]
    cache: true
  lint:
    command: ruff
    args: [check, .]
    inputs: ["**/*.py"]
    cache: true
`, config.Name, strings.Join(config.Tags, ", ")),
	}

	if config.DryRun {
		for name := range templates {
			files = append(files, filepath.Join(config.FullPath, name))
		}
		return files, nil
	}

	dirs := []string{
		config.FullPath,
		filepath.Join(config.FullPath, packageName),
		filepath.Join(config.FullPath, "tests"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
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

// PythonLibGenerator generates Python libraries.
type PythonLibGenerator struct{}

// Generate creates a Python library.
func (g *PythonLibGenerator) Generate(config Config) ([]string, error) {
	files := []string{}
	packageName := toPythonPackageName(config.Name)

	templates := map[string]string{
		"pyproject.toml": fmt.Sprintf(`[build-system]
requires = ["setuptools>=61.0", "wheel"]
build-backend = "setuptools.build_meta"

[project]
name = "%s"
version = "0.1.0"
description = "A Python library"
readme = "README.md"
requires-python = ">=3.9"
dependencies = []

[project.optional-dependencies]
dev = ["pytest>=7.0", "pytest-cov>=4.0", "black>=23.0", "ruff>=0.1.0"]

[tool.pytest.ini_options]
testpaths = ["tests"]

[tool.black]
line-length = 88

[tool.ruff]
line-length = 88
select = ["E", "F", "I", "N", "W"]

[tool.setuptools.packages.find]
where = ["src"]
`, config.Name),

		fmt.Sprintf("src/%s/__init__.py", packageName): fmt.Sprintf(`"""%s - A Python library."""

__version__ = "0.1.0"

from .core import hello, add

__all__ = ["hello", "add"]
`, config.Name),

		fmt.Sprintf("src/%s/core.py", packageName): `"""Core functionality."""


def hello(name: str = "World") -> str:
    """Return a greeting message."""
    return f"Hello, {name}!"


def add(a: int, b: int) -> int:
    """Return the sum of two integers."""
    return a + b
`,

		"tests/__init__.py": `"""Test package."""
`,

		"tests/test_core.py": fmt.Sprintf(`"""Tests for %s core module."""

from %s import hello, add


class TestHello:
    def test_hello_default(self):
        assert hello() == "Hello, World!"

    def test_hello_with_name(self):
        assert hello("Python") == "Hello, Python!"


class TestAdd:
    def test_add_positive(self):
        assert add(2, 3) == 5

    def test_add_negative(self):
        assert add(-1, -2) == -3
`, config.Name, packageName),

		"README.md": fmt.Sprintf(`# %s

A Python library.

## Installation

%sbash
pip install -e ".[dev]"
%s

## Usage

%spython
from %s import hello, add

message = hello("World")
result = add(1, 2)
%s

## Test

%sbash
pytest
%s
`, config.Name, "```", "```", "```", packageName, "```", "```", "```"),

		"project.yaml": fmt.Sprintf(`name: %s
type: library
tags: [%s]

tasks:
  install:
    command: pip
    args: [install, -e, ".[dev]"]
    cache: false
  build:
    command: python
    args: [-m, build]
    inputs: ["src/**/*.py", pyproject.toml]
    outputs: [dist/]
    cache: true
  test:
    command: pytest
    args: [-v, --cov=%s]
    inputs: ["src/**/*.py", "tests/**/*.py"]
    cache: true
  lint:
    command: ruff
    args: [check, .]
    inputs: ["**/*.py"]
    cache: true
`, config.Name, strings.Join(config.Tags, ", "), packageName),
	}

	if config.DryRun {
		for name := range templates {
			files = append(files, filepath.Join(config.FullPath, name))
		}
		return files, nil
	}

	dirs := []string{
		config.FullPath,
		filepath.Join(config.FullPath, "src", packageName),
		filepath.Join(config.FullPath, "tests"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}

	for name, content := range templates {
		filePath := filepath.Join(config.FullPath, name)
		if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory for %s: %w", name, err)
		}
		if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
			return nil, fmt.Errorf("failed to create %s: %w", name, err)
		}
		files = append(files, filePath)
	}

	return files, nil
}

func toPythonPackageName(name string) string {
	name = strings.ReplaceAll(name, "-", "_")
	result := strings.Builder{}
	for _, c := range name {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			result.WriteRune(c)
		}
	}
	return result.String()
}
