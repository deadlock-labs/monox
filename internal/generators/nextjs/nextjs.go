// Package nextjs provides generators for Next.js applications.
package nextjs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// AppConfig holds configuration for Next.js app generation.
type AppConfig struct {
	Name       string
	Directory  string
	Tags       []string
	Style      string // css, scss, tailwind, styled-components, emotion
	AppRouter  bool   // Use App Router (Next.js 13+) vs Pages Router
	SrcDir     bool   // Use src directory
	TypeScript bool
	ESLint     bool
	Turbopack  bool   // Use Turbopack for development
	Import     string // Import alias (e.g., @/*)
}

// GenerateApp generates a new Next.js application.
func GenerateApp(config AppConfig) ([]string, error) {
	if config.Name == "" {
		return nil, fmt.Errorf("name is required")
	}

	if config.Directory == "" {
		config.Directory = filepath.Join("apps", config.Name)
	}

	if config.Style == "" {
		config.Style = "tailwind"
	}

	if config.Import == "" {
		config.Import = "@/*"
	}

	var createdFiles []string

	// Create directory structure
	baseDir := config.Directory
	if config.SrcDir {
		baseDir = filepath.Join(config.Directory, "src")
	}

	var dirs []string
	if config.AppRouter {
		dirs = []string{
			config.Directory,
			baseDir,
			filepath.Join(baseDir, "app"),
			filepath.Join(baseDir, "components"),
			filepath.Join(config.Directory, "public"),
		}
	} else {
		dirs = []string{
			config.Directory,
			baseDir,
			filepath.Join(baseDir, "pages"),
			filepath.Join(baseDir, "pages", "api"),
			filepath.Join(baseDir, "components"),
			filepath.Join(baseDir, "styles"),
			filepath.Join(config.Directory, "public"),
		}
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return createdFiles, err
		}
	}

	ext := "js"
	if config.TypeScript {
		ext = "ts"
	}

	// package.json
	packageJSON := map[string]interface{}{
		"name":    config.Name,
		"version": "0.1.0",
		"private": true,
		"scripts": map[string]string{
			"dev":   "next dev",
			"build": "next build",
			"start": "next start",
			"lint":  "next lint",
		},
		"dependencies": map[string]string{
			"next":      "14.0.4",
			"react":     "^18",
			"react-dom": "^18",
		},
		"devDependencies": map[string]string{
			"eslint":             "^8",
			"eslint-config-next": "14.0.4",
		},
	}

	if config.TypeScript {
		packageJSON["devDependencies"].(map[string]string)["typescript"] = "^5"
		packageJSON["devDependencies"].(map[string]string)["@types/node"] = "^20"
		packageJSON["devDependencies"].(map[string]string)["@types/react"] = "^18"
		packageJSON["devDependencies"].(map[string]string)["@types/react-dom"] = "^18"
	}

	if config.Style == "tailwind" {
		packageJSON["devDependencies"].(map[string]string)["tailwindcss"] = "^3.3.0"
		packageJSON["devDependencies"].(map[string]string)["autoprefixer"] = "^10.0.1"
		packageJSON["devDependencies"].(map[string]string)["postcss"] = "^8"
	}

	if config.Style == "sass" || config.Style == "scss" {
		packageJSON["devDependencies"].(map[string]string)["sass"] = "^1.69.0"
	}

	if config.Turbopack {
		packageJSON["scripts"].(map[string]string)["dev"] = "next dev --turbo"
	}

	packageJSONPath := filepath.Join(config.Directory, "package.json")
	data, _ := json.MarshalIndent(packageJSON, "", "  ")
	if err := os.WriteFile(packageJSONPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, packageJSONPath)

	// next.config.mjs
	nextConfigContent := `/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
};

export default nextConfig;
`
	nextConfigPath := filepath.Join(config.Directory, "next.config.mjs")
	if err := os.WriteFile(nextConfigPath, []byte(nextConfigContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, nextConfigPath)

	// tsconfig.json
	if config.TypeScript {
		tsConfig := map[string]interface{}{
			"compilerOptions": map[string]interface{}{
				"lib":               []string{"dom", "dom.iterable", "esnext"},
				"allowJs":           true,
				"skipLibCheck":      true,
				"strict":            true,
				"noEmit":            true,
				"esModuleInterop":   true,
				"module":            "esnext",
				"moduleResolution":  "bundler",
				"resolveJsonModule": true,
				"isolatedModules":   true,
				"jsx":               "preserve",
				"incremental":       true,
				"plugins":           []map[string]string{{"name": "next"}},
				"paths": map[string][]string{
					"@/*": {"./*"},
				},
			},
			"include": []string{"next-env.d.ts", "**/*.ts", "**/*.tsx", ".next/types/**/*.ts"},
			"exclude": []string{"node_modules"},
		}
		if config.SrcDir {
			tsConfig["compilerOptions"].(map[string]interface{})["paths"] = map[string][]string{
				"@/*": {"./src/*"},
			}
		}
		tsConfigPath := filepath.Join(config.Directory, "tsconfig.json")
		data, _ := json.MarshalIndent(tsConfig, "", "  ")
		if err := os.WriteFile(tsConfigPath, data, 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, tsConfigPath)
	}

	// Generate App Router or Pages Router files
	if config.AppRouter {
		files, err := generateAppRouter(config, baseDir, ext)
		if err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, files...)
	} else {
		files, err := generatePagesRouter(config, baseDir, ext)
		if err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, files...)
	}

	// Tailwind config
	if config.Style == "tailwind" {
		contentPaths := `["./pages/**/*.{js,ts,jsx,tsx,mdx}", "./components/**/*.{js,ts,jsx,tsx,mdx}", "./app/**/*.{js,ts,jsx,tsx,mdx}"]`
		if config.SrcDir {
			contentPaths = `["./src/pages/**/*.{js,ts,jsx,tsx,mdx}", "./src/components/**/*.{js,ts,jsx,tsx,mdx}", "./src/app/**/*.{js,ts,jsx,tsx,mdx}"]`
		}

		tailwindConfig := fmt.Sprintf(`import type { Config } from "tailwindcss";

const config: Config = {
  content: %s,
  theme: {
    extend: {
      backgroundImage: {
        "gradient-radial": "radial-gradient(var(--tw-gradient-stops))",
        "gradient-conic":
          "conic-gradient(from 180deg at 50%% 50%%, var(--tw-gradient-stops))",
      },
    },
  },
  plugins: [],
};
export default config;
`, contentPaths)
		tailwindPath := filepath.Join(config.Directory, "tailwind.config.ts")
		if err := os.WriteFile(tailwindPath, []byte(tailwindConfig), 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, tailwindPath)

		postcssConfig := `module.exports = {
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

	// .eslintrc.json
	if config.ESLint {
		eslintConfig := map[string]interface{}{
			"extends": "next/core-web-vitals",
		}
		eslintPath := filepath.Join(config.Directory, ".eslintrc.json")
		data, _ := json.MarshalIndent(eslintConfig, "", "  ")
		if err := os.WriteFile(eslintPath, data, 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, eslintPath)
	}

	// project.yaml
	projectConfig := map[string]interface{}{
		"name": config.Name,
		"type": "application",
		"tags": config.Tags,
		"tasks": map[string]interface{}{
			"build": map[string]interface{}{
				"command":   "npx",
				"args":      []string{"next", "build"},
				"inputs":    []string{"src/**/*", "app/**/*", "pages/**/*", "components/**/*", "public/**/*", "next.config.*", "package.json"},
				"outputs":   []string{".next"},
				"cache":     true,
				"dependsOn": []string{"^build"},
			},
			"dev": map[string]interface{}{
				"command": "npx",
				"args":    []string{"next", "dev", "--port", "3000"},
			},
			"start": map[string]interface{}{
				"command":   "npx",
				"args":      []string{"next", "start"},
				"dependsOn": []string{"build"},
			},
			"lint": map[string]interface{}{
				"command": "npx",
				"args":    []string{"next", "lint"},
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

	// .gitignore
	gitignoreContent := `# Dependencies
/node_modules
/.pnp
.pnp.js

# Next.js
/.next/
/out/

# Production
/build

# Misc
.DS_Store
*.pem

# Debug
npm-debug.log*

# Local env files
.env*.local

# TypeScript
*.tsbuildinfo
next-env.d.ts
`
	gitignorePath := filepath.Join(config.Directory, ".gitignore")
	if err := os.WriteFile(gitignorePath, []byte(gitignoreContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, gitignorePath)

	// README.md
	readmeContent := fmt.Sprintf(`# %s

A Next.js application generated with [Monox](https://github.com/deadlock-labs/monox).

## Getting Started

Install dependencies:

`+"```bash"+`
npm install
`+"```"+`

Run the development server:

`+"```bash"+`
monox run dev --projects=%s
`+"```"+`

Open [http://localhost:3000](http://localhost:3000) with your browser.

## Build

`+"```bash"+`
monox run build --projects=%s
`+"```"+`
`, config.Name, config.Name, config.Name)
	readmePath := filepath.Join(config.Directory, "README.md")
	if err := os.WriteFile(readmePath, []byte(readmeContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, readmePath)

	return createdFiles, nil
}

func generateAppRouter(config AppConfig, baseDir, ext string) ([]string, error) {
	var createdFiles []string

	tsxExt := "jsx"
	if config.TypeScript {
		tsxExt = "tsx"
	}

	// app/layout.tsx
	layoutContent := fmt.Sprintf(`import type { Metadata } from "next";
import { Inter } from "next/font/google";
import "./globals.css";

const inter = Inter({ subsets: ["latin"] });

export const metadata: Metadata = {
  title: "%s",
  description: "Generated by Monox",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      <body className={inter.className}>{children}</body>
    </html>
  );
}
`, config.Name)
	layoutPath := filepath.Join(baseDir, "app", "layout."+tsxExt)
	if err := os.WriteFile(layoutPath, []byte(layoutContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, layoutPath)

	// app/page.tsx
	pageContent := fmt.Sprintf(`export default function Home() {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center p-24">
      <div className="z-10 max-w-5xl w-full items-center justify-center font-mono text-sm lg:flex">
        <h1 className="text-4xl font-bold">Welcome to %s</h1>
      </div>
    </main>
  );
}
`, config.Name)
	pagePath := filepath.Join(baseDir, "app", "page."+tsxExt)
	if err := os.WriteFile(pagePath, []byte(pageContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, pagePath)

	// app/globals.css
	globalsContent := `@tailwind base;
@tailwind components;
@tailwind utilities;

:root {
  --foreground-rgb: 0, 0, 0;
  --background-start-rgb: 214, 219, 220;
  --background-end-rgb: 255, 255, 255;
}

@media (prefers-color-scheme: dark) {
  :root {
    --foreground-rgb: 255, 255, 255;
    --background-start-rgb: 0, 0, 0;
    --background-end-rgb: 0, 0, 0;
  }
}

body {
  color: rgb(var(--foreground-rgb));
  background: linear-gradient(
      to bottom,
      transparent,
      rgb(var(--background-end-rgb))
    )
    rgb(var(--background-start-rgb));
}
`
	globalsPath := filepath.Join(baseDir, "app", "globals.css")
	if err := os.WriteFile(globalsPath, []byte(globalsContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, globalsPath)

	// app/api/hello/route.ts
	apiDir := filepath.Join(baseDir, "app", "api", "hello")
	if err := os.MkdirAll(apiDir, 0755); err != nil {
		return createdFiles, err
	}
	apiContent := `import { NextResponse } from 'next/server';

export async function GET() {
  return NextResponse.json({ message: 'Hello from API!' });
}
`
	apiPath := filepath.Join(apiDir, "route."+ext)
	if err := os.WriteFile(apiPath, []byte(apiContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, apiPath)

	return createdFiles, nil
}

func generatePagesRouter(config AppConfig, baseDir, ext string) ([]string, error) {
	var createdFiles []string

	tsxExt := "jsx"
	if config.TypeScript {
		tsxExt = "tsx"
	}

	// pages/_app.tsx
	appContent := `import '@/styles/globals.css';
import type { AppProps } from 'next/app';

export default function App({ Component, pageProps }: AppProps) {
  return <Component {...pageProps} />;
}
`
	appPath := filepath.Join(baseDir, "pages", "_app."+tsxExt)
	if err := os.WriteFile(appPath, []byte(appContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, appPath)

	// pages/index.tsx
	indexContent := fmt.Sprintf(`import Head from 'next/head';

export default function Home() {
  return (
    <>
      <Head>
        <title>%s</title>
        <meta name="description" content="Generated by Monox" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
      </Head>
      <main>
        <h1>Welcome to %s</h1>
      </main>
    </>
  );
}
`, config.Name, config.Name)
	indexPath := filepath.Join(baseDir, "pages", "index."+tsxExt)
	if err := os.WriteFile(indexPath, []byte(indexContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, indexPath)

	// pages/api/hello.ts
	apiContent := `import type { NextApiRequest, NextApiResponse } from 'next';

export default function handler(req: NextApiRequest, res: NextApiResponse) {
  res.status(200).json({ name: 'Hello' });
}
`
	apiPath := filepath.Join(baseDir, "pages", "api", "hello."+ext)
	if err := os.WriteFile(apiPath, []byte(apiContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, apiPath)

	// styles/globals.css
	stylesDir := filepath.Join(baseDir, "styles")
	if err := os.MkdirAll(stylesDir, 0755); err != nil {
		return createdFiles, err
	}

	globalsContent := `@tailwind base;
@tailwind components;
@tailwind utilities;

html, body {
  padding: 0;
  margin: 0;
  font-family: -apple-system, BlinkMacSystemFont, Segoe UI, Roboto, sans-serif;
}

* {
  box-sizing: border-box;
}
`
	globalsPath := filepath.Join(stylesDir, "globals.css")
	if err := os.WriteFile(globalsPath, []byte(globalsContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, globalsPath)

	return createdFiles, nil
}
