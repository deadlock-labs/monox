// Package react provides generators for React applications and libraries.
package react

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

// titleCase converts a string to title case.
func titleCase(s string) string {
	return cases.Title(language.English).String(s)
}

// AppConfig holds configuration for React app generation.
type AppConfig struct {
	Name       string
	Directory  string
	Tags       []string
	Style      string // css, scss, styled-components, emotion, tailwind
	Routing    bool
	UnitTest   string // jest, vitest
	E2ETest    string // cypress, playwright, none
	Bundler    string // vite, webpack
	TypeScript bool
	StrictMode bool
}

// LibConfig holds configuration for React library generation.
type LibConfig struct {
	Name        string
	Directory   string
	Tags        []string
	Style       string
	UnitTest    string
	Publishable bool
	Buildable   bool
	TypeScript  bool
}

// GenerateApp generates a new React application.
func GenerateApp(config AppConfig) ([]string, error) {
	if config.Name == "" {
		return nil, fmt.Errorf("name is required")
	}

	if config.Directory == "" {
		config.Directory = filepath.Join("apps", config.Name)
	}

	if config.Style == "" {
		config.Style = "css"
	}
	if config.UnitTest == "" {
		config.UnitTest = "vitest"
	}
	if config.Bundler == "" {
		config.Bundler = "vite"
	}

	var createdFiles []string

	// Create directory structure
	dirs := []string{
		config.Directory,
		filepath.Join(config.Directory, "src"),
		filepath.Join(config.Directory, "src", "app"),
		filepath.Join(config.Directory, "src", "assets"),
		filepath.Join(config.Directory, "public"),
	}

	if config.E2ETest != "" && config.E2ETest != "none" {
		dirs = append(dirs, filepath.Join(config.Directory, "e2e"))
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return createdFiles, err
		}
	}

	// Generate files based on bundler
	if config.Bundler == "vite" {
		files, err := generateViteReactApp(config)
		if err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, files...)
	} else {
		files, err := generateWebpackReactApp(config)
		if err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, files...)
	}

	return createdFiles, nil
}

func generateViteReactApp(config AppConfig) ([]string, error) {
	var createdFiles []string
	ext := "jsx"
	if config.TypeScript {
		ext = "tsx"
	}

	// package.json
	packageJSON := map[string]interface{}{
		"name":    config.Name,
		"version": "0.0.1",
		"private": true,
		"type":    "module",
		"scripts": map[string]string{
			"dev":     "vite",
			"build":   "vite build",
			"preview": "vite preview",
			"lint":    "eslint src --ext ts,tsx --report-unused-disable-directives --max-warnings 0",
			"test":    "vitest",
		},
		"dependencies": map[string]string{
			"react":     "^18.2.0",
			"react-dom": "^18.2.0",
		},
		"devDependencies": map[string]string{
			"@types/react":              "^18.2.0",
			"@types/react-dom":          "^18.2.0",
			"@vitejs/plugin-react":      "^4.2.0",
			"eslint":                    "^8.55.0",
			"eslint-plugin-react":       "^7.33.0",
			"eslint-plugin-react-hooks": "^4.6.0",
			"vite":                      "^5.0.0",
			"vitest":                    "^1.0.0",
			"@testing-library/react":    "^14.0.0",
			"@testing-library/jest-dom": "^6.0.0",
			"jsdom":                     "^23.0.0",
		},
	}

	if config.TypeScript {
		packageJSON["devDependencies"].(map[string]string)["typescript"] = "^5.3.0"
	}

	if config.Routing {
		packageJSON["dependencies"].(map[string]string)["react-router-dom"] = "^6.20.0"
	}

	if config.Style == "tailwind" {
		packageJSON["devDependencies"].(map[string]string)["tailwindcss"] = "^3.4.0"
		packageJSON["devDependencies"].(map[string]string)["autoprefixer"] = "^10.4.0"
		packageJSON["devDependencies"].(map[string]string)["postcss"] = "^8.4.0"
	}

	if config.Style == "styled-components" {
		packageJSON["dependencies"].(map[string]string)["styled-components"] = "^6.1.0"
	}

	if config.Style == "emotion" {
		packageJSON["dependencies"].(map[string]string)["@emotion/react"] = "^11.11.0"
		packageJSON["dependencies"].(map[string]string)["@emotion/styled"] = "^11.11.0"
	}

	packageJSONPath := filepath.Join(config.Directory, "package.json")
	data, _ := json.MarshalIndent(packageJSON, "", "  ")
	if err := os.WriteFile(packageJSONPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, packageJSONPath)

	// vite.config.ts
	viteConfigContent := `import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  server: {
    port: 4200,
    host: 'localhost',
  },
  build: {
    outDir: 'dist',
    reportCompressedSize: true,
    commonjsOptions: {
      transformMixedEsModules: true,
    },
  },
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: './src/test-setup.ts',
    include: ['src/**/*.{test,spec}.{js,mjs,cjs,ts,mts,cts,jsx,tsx}'],
  },
});
`
	viteConfigPath := filepath.Join(config.Directory, "vite.config.ts")
	if err := os.WriteFile(viteConfigPath, []byte(viteConfigContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, viteConfigPath)

	// index.html
	indexHTML := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <link rel="icon" type="image/svg+xml" href="/vite.svg" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>%s</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.%s"></script>
  </body>
</html>
`, config.Name, ext)
	indexHTMLPath := filepath.Join(config.Directory, "index.html")
	if err := os.WriteFile(indexHTMLPath, []byte(indexHTML), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, indexHTMLPath)

	// src/main.tsx
	mainContent := `import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './app/App';
import './index.css';

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
);
`
	mainPath := filepath.Join(config.Directory, "src", "main."+ext)
	if err := os.WriteFile(mainPath, []byte(mainContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, mainPath)

	// src/app/App.tsx
	appContent := fmt.Sprintf(`import './App.css';

function App() {
  return (
    <div className="app">
      <header className="app-header">
        <h1>Welcome to %s</h1>
        <p>Edit <code>src/app/App.%s</code> and save to reload.</p>
      </header>
    </div>
  );
}

export default App;
`, config.Name, ext)
	appPath := filepath.Join(config.Directory, "src", "app", "App."+ext)
	if err := os.WriteFile(appPath, []byte(appContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, appPath)

	// src/app/App.css
	appCSSContent := `.app {
  text-align: center;
}

.app-header {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  font-size: calc(10px + 2vmin);
}

.app-header h1 {
  color: #61dafb;
}
`
	appCSSPath := filepath.Join(config.Directory, "src", "app", "App.css")
	if err := os.WriteFile(appCSSPath, []byte(appCSSContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, appCSSPath)

	// src/index.css
	indexCSSContent := `:root {
  font-family: Inter, system-ui, Avenir, Helvetica, Arial, sans-serif;
  line-height: 1.5;
  font-weight: 400;
  color-scheme: light dark;
  color: rgba(255, 255, 255, 0.87);
  background-color: #242424;
}

* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body {
  min-width: 320px;
  min-height: 100vh;
}
`
	indexCSSPath := filepath.Join(config.Directory, "src", "index.css")
	if err := os.WriteFile(indexCSSPath, []byte(indexCSSContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, indexCSSPath)

	// src/test-setup.ts
	testSetupContent := `import '@testing-library/jest-dom';
`
	testSetupPath := filepath.Join(config.Directory, "src", "test-setup.ts")
	if err := os.WriteFile(testSetupPath, []byte(testSetupContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, testSetupPath)

	// src/app/App.spec.tsx
	appSpecContent := fmt.Sprintf(`import { render, screen } from '@testing-library/react';
import App from './App';

describe('App', () => {
  it('should render successfully', () => {
    render(<App />);
    expect(screen.getByText('Welcome to %s')).toBeInTheDocument();
  });
});
`, config.Name)
	appSpecPath := filepath.Join(config.Directory, "src", "app", "App.spec."+ext)
	if err := os.WriteFile(appSpecPath, []byte(appSpecContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, appSpecPath)

	// tsconfig.json
	if config.TypeScript {
		tsConfig := map[string]interface{}{
			"compilerOptions": map[string]interface{}{
				"target":                     "ES2020",
				"useDefineForClassFields":    true,
				"lib":                        []string{"ES2020", "DOM", "DOM.Iterable"},
				"module":                     "ESNext",
				"skipLibCheck":               true,
				"moduleResolution":           "bundler",
				"allowImportingTsExtensions": true,
				"resolveJsonModule":          true,
				"isolatedModules":            true,
				"noEmit":                     true,
				"jsx":                        "react-jsx",
				"strict":                     true,
				"noUnusedLocals":             true,
				"noUnusedParameters":         true,
				"noFallthroughCasesInSwitch": true,
				"types":                      []string{"vitest/globals"},
			},
			"include": []string{"src"},
			"references": []map[string]string{
				{"path": "./tsconfig.node.json"},
			},
		}
		tsConfigPath := filepath.Join(config.Directory, "tsconfig.json")
		data, _ := json.MarshalIndent(tsConfig, "", "  ")
		if err := os.WriteFile(tsConfigPath, data, 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, tsConfigPath)

		tsConfigNode := map[string]interface{}{
			"compilerOptions": map[string]interface{}{
				"composite":                    true,
				"skipLibCheck":                 true,
				"module":                       "ESNext",
				"moduleResolution":             "bundler",
				"allowSyntheticDefaultImports": true,
			},
			"include": []string{"vite.config.ts"},
		}
		tsConfigNodePath := filepath.Join(config.Directory, "tsconfig.node.json")
		data, _ = json.MarshalIndent(tsConfigNode, "", "  ")
		if err := os.WriteFile(tsConfigNodePath, data, 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, tsConfigNodePath)
	}

	// project.yaml
	projectConfig := map[string]interface{}{
		"name": config.Name,
		"type": "application",
		"tags": config.Tags,
		"tasks": map[string]interface{}{
			"build": map[string]interface{}{
				"command":   "npx",
				"args":      []string{"vite", "build"},
				"inputs":    []string{"src/**/*", "public/**/*", "index.html", "vite.config.ts", "package.json"},
				"outputs":   []string{"dist"},
				"cache":     true,
				"dependsOn": []string{"^build"},
			},
			"serve": map[string]interface{}{
				"command": "npx",
				"args":    []string{"vite", "--port", "4200"},
			},
			"test": map[string]interface{}{
				"command": "npx",
				"args":    []string{"vitest", "run"},
				"inputs":  []string{"src/**/*"},
				"cache":   true,
			},
			"lint": map[string]interface{}{
				"command": "npx",
				"args":    []string{"eslint", "src", "--ext", "ts,tsx"},
				"cache":   true,
			},
		},
	}
	projectConfigPath := filepath.Join(config.Directory, "project.yaml")
	data, _ = yaml.Marshal(projectConfig)
	if err := os.WriteFile(projectConfigPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, projectConfigPath)

	// .eslintrc.cjs
	eslintContent := `module.exports = {
  root: true,
  env: { browser: true, es2020: true },
  extends: [
    'eslint:recommended',
    'plugin:react/recommended',
    'plugin:react/jsx-runtime',
    'plugin:react-hooks/recommended',
  ],
  ignorePatterns: ['dist', '.eslintrc.cjs'],
  parserOptions: { ecmaVersion: 'latest', sourceType: 'module' },
  settings: { react: { version: '18.2' } },
  plugins: ['react-refresh'],
  rules: {
    'react-refresh/only-export-components': [
      'warn',
      { allowConstantExport: true },
    ],
  },
};
`
	eslintPath := filepath.Join(config.Directory, ".eslintrc.cjs")
	if err := os.WriteFile(eslintPath, []byte(eslintContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, eslintPath)

	// README.md
	readmeContent := fmt.Sprintf(`# %s

This project was generated with [Monox](https://github.com/deadlock-labs/monox).

## Development

Run the development server:

`+"```bash"+`
monox run serve --projects=%s
`+"```"+`

## Build

Build the project:

`+"```bash"+`
monox run build --projects=%s
`+"```"+`

## Testing

Run tests:

`+"```bash"+`
monox run test --projects=%s
`+"```"+`

## Linting

Run linting:

`+"```bash"+`
monox run lint --projects=%s
`+"```"+`
`, config.Name, config.Name, config.Name, config.Name, config.Name)
	readmePath := filepath.Join(config.Directory, "README.md")
	if err := os.WriteFile(readmePath, []byte(readmeContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, readmePath)

	// Tailwind config if needed
	if config.Style == "tailwind" {
		tailwindConfig := `/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {},
  },
  plugins: [],
};
`
		tailwindPath := filepath.Join(config.Directory, "tailwind.config.js")
		if err := os.WriteFile(tailwindPath, []byte(tailwindConfig), 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, tailwindPath)

		postcssConfig := `export default {
  plugins: {
    tailwindcss: {},
    autoprefixer: {},
  },
};
`
		postcssPath := filepath.Join(config.Directory, "postcss.config.js")
		if err := os.WriteFile(postcssPath, []byte(postcssConfig), 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, postcssPath)
	}

	return createdFiles, nil
}

func generateWebpackReactApp(config AppConfig) ([]string, error) {
	// Similar to Vite but with Webpack configuration
	// For brevity, returning empty - implement if needed
	return generateViteReactApp(config)
}

// GenerateLib generates a new React library.
func GenerateLib(config LibConfig) ([]string, error) {
	if config.Name == "" {
		return nil, fmt.Errorf("name is required")
	}

	if config.Directory == "" {
		config.Directory = filepath.Join("libs", config.Name)
	}

	var createdFiles []string

	// Create directory structure
	dirs := []string{
		config.Directory,
		filepath.Join(config.Directory, "src"),
		filepath.Join(config.Directory, "src", "lib"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return createdFiles, err
		}
	}

	ext := "jsx"
	if config.TypeScript {
		ext = "tsx"
	}

	// package.json
	packageJSON := map[string]interface{}{
		"name":    fmt.Sprintf("@%s/%s", "monox", config.Name),
		"version": "0.0.1",
		"type":    "module",
		"main":    "./src/index.ts",
		"types":   "./src/index.ts",
		"exports": map[string]interface{}{
			".": map[string]string{
				"import": "./src/index.ts",
				"types":  "./src/index.ts",
			},
		},
		"scripts": map[string]string{
			"test": "vitest",
			"lint": "eslint src --ext ts,tsx",
		},
		"peerDependencies": map[string]string{
			"react":     "^18.0.0",
			"react-dom": "^18.0.0",
		},
		"devDependencies": map[string]string{
			"@types/react":           "^18.2.0",
			"@types/react-dom":       "^18.2.0",
			"react":                  "^18.2.0",
			"react-dom":              "^18.2.0",
			"vitest":                 "^1.0.0",
			"@testing-library/react": "^14.0.0",
		},
	}

	if config.TypeScript {
		packageJSON["devDependencies"].(map[string]string)["typescript"] = "^5.3.0"
	}

	packageJSONPath := filepath.Join(config.Directory, "package.json")
	data, _ := json.MarshalIndent(packageJSON, "", "  ")
	if err := os.WriteFile(packageJSONPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, packageJSONPath)

	// src/index.ts
	indexContent := `export * from './lib/` + config.Name + `';
`
	indexPath := filepath.Join(config.Directory, "src", "index.ts")
	if err := os.WriteFile(indexPath, []byte(indexContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, indexPath)

	// src/lib/component.tsx
	componentName := titleCase(strings.ReplaceAll(config.Name, "-", ""))
	componentContent := fmt.Sprintf(`import './styles.css';

export interface %sProps {
  children?: React.ReactNode;
}

export function %s({ children }: %sProps) {
  return (
    <div className="%s">
      <h1>Welcome to %s!</h1>
      {children}
    </div>
  );
}

export default %s;
`, componentName, componentName, componentName, config.Name, componentName, componentName)
	componentPath := filepath.Join(config.Directory, "src", "lib", config.Name+"."+ext)
	if err := os.WriteFile(componentPath, []byte(componentContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, componentPath)

	// src/lib/styles.css
	stylesContent := fmt.Sprintf(`.%s {
  padding: 20px;
  border-radius: 8px;
  background: linear-gradient(135deg, #667eea 0%%, #764ba2 100%%);
  color: white;
}
`, config.Name)
	stylesPath := filepath.Join(config.Directory, "src", "lib", "styles.css")
	if err := os.WriteFile(stylesPath, []byte(stylesContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, stylesPath)

	// src/lib/component.spec.tsx
	specContent := fmt.Sprintf(`import { render, screen } from '@testing-library/react';
import { %s } from './%s';

describe('%s', () => {
  it('should render successfully', () => {
    render(<%s />);
    expect(screen.getByText('Welcome to %s!')).toBeInTheDocument();
  });
});
`, componentName, config.Name, componentName, componentName, componentName)
	specPath := filepath.Join(config.Directory, "src", "lib", config.Name+".spec."+ext)
	if err := os.WriteFile(specPath, []byte(specContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, specPath)

	// project.yaml
	projectConfig := map[string]interface{}{
		"name": config.Name,
		"type": "library",
		"tags": config.Tags,
		"tasks": map[string]interface{}{
			"build": map[string]interface{}{
				"command": "npx",
				"args":    []string{"tsc", "--noEmit"},
				"inputs":  []string{"src/**/*", "package.json", "tsconfig.json"},
				"cache":   true,
			},
			"test": map[string]interface{}{
				"command": "npx",
				"args":    []string{"vitest", "run"},
				"inputs":  []string{"src/**/*"},
				"cache":   true,
			},
			"lint": map[string]interface{}{
				"command": "npx",
				"args":    []string{"eslint", "src", "--ext", "ts,tsx"},
				"cache":   true,
			},
		},
	}
	projectConfigPath := filepath.Join(config.Directory, "project.yaml")
	data, _ = yaml.Marshal(projectConfig)
	if err := os.WriteFile(projectConfigPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, projectConfigPath)

	// tsconfig.json
	if config.TypeScript {
		tsConfig := map[string]interface{}{
			"compilerOptions": map[string]interface{}{
				"target":           "ES2020",
				"module":           "ESNext",
				"lib":              []string{"ES2020", "DOM"},
				"jsx":              "react-jsx",
				"declaration":      true,
				"strict":           true,
				"moduleResolution": "bundler",
				"skipLibCheck":     true,
				"esModuleInterop":  true,
			},
			"include": []string{"src"},
		}
		tsConfigPath := filepath.Join(config.Directory, "tsconfig.json")
		data, _ := json.MarshalIndent(tsConfig, "", "  ")
		if err := os.WriteFile(tsConfigPath, data, 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, tsConfigPath)
	}

	// README.md
	readmeContent := fmt.Sprintf(`# %s

React library generated with [Monox](https://github.com/deadlock-labs/monox).

## Usage

`+"```tsx"+`
import { %s } from '@monox/%s';

function App() {
  return <%s>Hello World</%s>;
}
`+"```"+`

## Testing

`+"```bash"+`
monox run test --projects=%s
`+"```"+`
`, config.Name, componentName, config.Name, componentName, componentName, config.Name)
	readmePath := filepath.Join(config.Directory, "README.md")
	if err := os.WriteFile(readmePath, []byte(readmeContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, readmePath)

	return createdFiles, nil
}
