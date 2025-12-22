// Package generators provides JS framework generators.
package generators

import (
	"github.com/deadlock-labs/monox/internal/generators/angular"
	"github.com/deadlock-labs/monox/internal/generators/nextjs"
	"github.com/deadlock-labs/monox/internal/generators/react"
)

// ReactAppGenerator generates React applications.
type ReactAppGenerator struct{}

// Generate creates a new React application.
func (g *ReactAppGenerator) Generate(config Config) ([]string, error) {
	reactConfig := react.AppConfig{
		Name:       config.Name,
		Directory:  config.FullPath,
		Tags:       config.Tags,
		Style:      config.Style,
		Routing:    config.Routing,
		TypeScript: config.TypeScript,
		Bundler:    config.Bundler,
		UnitTest:   config.UnitTest,
		E2ETest:    config.E2ETest,
		StrictMode: true,
	}

	// Set defaults
	if reactConfig.Style == "" {
		reactConfig.Style = "css"
	}
	if reactConfig.Bundler == "" {
		reactConfig.Bundler = "vite"
	}
	if reactConfig.UnitTest == "" {
		reactConfig.UnitTest = "vitest"
	}
	reactConfig.TypeScript = true // Default to TypeScript

	if config.DryRun {
		return []string{
			config.FullPath + "/package.json",
			config.FullPath + "/vite.config.ts",
			config.FullPath + "/index.html",
			config.FullPath + "/src/main.tsx",
			config.FullPath + "/src/app/App.tsx",
			config.FullPath + "/src/app/App.css",
			config.FullPath + "/src/index.css",
			config.FullPath + "/tsconfig.json",
			config.FullPath + "/project.yaml",
			config.FullPath + "/README.md",
		}, nil
	}

	return react.GenerateApp(reactConfig)
}

// ReactLibGenerator generates React libraries.
type ReactLibGenerator struct{}

// Generate creates a new React library.
func (g *ReactLibGenerator) Generate(config Config) ([]string, error) {
	reactConfig := react.LibConfig{
		Name:       config.Name,
		Directory:  config.FullPath,
		Tags:       config.Tags,
		Style:      config.Style,
		UnitTest:   config.UnitTest,
		TypeScript: true,
	}

	if config.DryRun {
		return []string{
			config.FullPath + "/package.json",
			config.FullPath + "/src/index.ts",
			config.FullPath + "/src/lib/" + config.Name + ".tsx",
			config.FullPath + "/src/lib/styles.css",
			config.FullPath + "/tsconfig.json",
			config.FullPath + "/project.yaml",
			config.FullPath + "/README.md",
		}, nil
	}

	return react.GenerateLib(reactConfig)
}

// AngularAppGenerator generates Angular applications.
type AngularAppGenerator struct{}

// Generate creates a new Angular application.
func (g *AngularAppGenerator) Generate(config Config) ([]string, error) {
	angularConfig := angular.AppConfig{
		Name:       config.Name,
		Directory:  config.FullPath,
		Tags:       config.Tags,
		Style:      config.Style,
		Routing:    config.Routing,
		Standalone: config.Standalone,
		SSR:        config.SSR,
		Prefix:     config.Prefix,
		Strict:     true,
	}

	// Set defaults
	if angularConfig.Style == "" {
		angularConfig.Style = "scss"
	}
	if angularConfig.Prefix == "" {
		angularConfig.Prefix = "app"
	}
	angularConfig.Standalone = true // Default to standalone components

	if config.DryRun {
		return []string{
			config.FullPath + "/package.json",
			config.FullPath + "/angular.json",
			config.FullPath + "/tsconfig.json",
			config.FullPath + "/src/main.ts",
			config.FullPath + "/src/index.html",
			config.FullPath + "/src/styles.scss",
			config.FullPath + "/src/app/app.component.ts",
			config.FullPath + "/src/app/app.component.html",
			config.FullPath + "/src/app/app.component.scss",
			config.FullPath + "/src/app/app.config.ts",
			config.FullPath + "/project.yaml",
			config.FullPath + "/README.md",
		}, nil
	}

	return angular.GenerateApp(angularConfig)
}

// AngularLibGenerator generates Angular libraries.
type AngularLibGenerator struct{}

// Generate creates a new Angular library.
func (g *AngularLibGenerator) Generate(config Config) ([]string, error) {
	angularConfig := angular.LibConfig{
		Name:      config.Name,
		Directory: config.FullPath,
		Tags:      config.Tags,
		Prefix:    config.Prefix,
	}

	if angularConfig.Prefix == "" {
		angularConfig.Prefix = "lib"
	}

	if config.DryRun {
		return []string{
			config.FullPath + "/package.json",
			config.FullPath + "/ng-package.json",
			config.FullPath + "/src/public-api.ts",
			config.FullPath + "/src/lib/" + config.Name + ".component.ts",
			config.FullPath + "/src/lib/" + config.Name + ".service.ts",
			config.FullPath + "/tsconfig.lib.json",
			config.FullPath + "/project.yaml",
			config.FullPath + "/README.md",
		}, nil
	}

	return angular.GenerateLib(angularConfig)
}

// NextAppGenerator generates Next.js applications.
type NextAppGenerator struct{}

// Generate creates a new Next.js application.
func (g *NextAppGenerator) Generate(config Config) ([]string, error) {
	nextConfig := nextjs.AppConfig{
		Name:       config.Name,
		Directory:  config.FullPath,
		Tags:       config.Tags,
		Style:      config.Style,
		AppRouter:  config.AppRouter,
		SrcDir:     config.SrcDir,
		TypeScript: config.TypeScript,
		ESLint:     config.ESLint,
	}

	// Set defaults
	if nextConfig.Style == "" {
		nextConfig.Style = "tailwind"
	}
	nextConfig.TypeScript = true // Default to TypeScript
	nextConfig.AppRouter = true  // Default to App Router
	nextConfig.ESLint = true

	if config.DryRun {
		return []string{
			config.FullPath + "/package.json",
			config.FullPath + "/next.config.mjs",
			config.FullPath + "/tsconfig.json",
			config.FullPath + "/tailwind.config.ts",
			config.FullPath + "/postcss.config.js",
			config.FullPath + "/app/layout.tsx",
			config.FullPath + "/app/page.tsx",
			config.FullPath + "/app/globals.css",
			config.FullPath + "/project.yaml",
			config.FullPath + "/README.md",
		}, nil
	}

	return nextjs.GenerateApp(nextConfig)
}
