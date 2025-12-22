// Package angular provides generators for Angular applications and libraries.
package angular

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

// AppConfig holds configuration for Angular app generation.
type AppConfig struct {
	Name       string
	Directory  string
	Tags       []string
	Style      string // css, scss, sass, less
	Routing    bool
	Standalone bool   // Standalone components (Angular 17+)
	SSR        bool   // Server-side rendering
	Prefix     string // Component selector prefix
	Strict     bool
}

// LibConfig holds configuration for Angular library generation.
type LibConfig struct {
	Name        string
	Directory   string
	Tags        []string
	Prefix      string
	Publishable bool
	Buildable   bool
}

// GenerateApp generates a new Angular application.
func GenerateApp(config AppConfig) ([]string, error) {
	if config.Name == "" {
		return nil, fmt.Errorf("name is required")
	}

	if config.Directory == "" {
		config.Directory = filepath.Join("apps", config.Name)
	}

	if config.Style == "" {
		config.Style = "scss"
	}

	if config.Prefix == "" {
		config.Prefix = "app"
	}

	var createdFiles []string

	// Create directory structure
	dirs := []string{
		config.Directory,
		filepath.Join(config.Directory, "src"),
		filepath.Join(config.Directory, "src", "app"),
		filepath.Join(config.Directory, "src", "assets"),
		filepath.Join(config.Directory, "src", "environments"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return createdFiles, err
		}
	}

	// package.json
	packageJSON := map[string]interface{}{
		"name":    config.Name,
		"version": "0.0.1",
		"scripts": map[string]string{
			"ng":    "ng",
			"start": "ng serve",
			"build": "ng build",
			"watch": "ng build --watch --configuration development",
			"test":  "ng test",
			"lint":  "ng lint",
		},
		"dependencies": map[string]string{
			"@angular/animations":               "^17.0.0",
			"@angular/common":                   "^17.0.0",
			"@angular/compiler":                 "^17.0.0",
			"@angular/core":                     "^17.0.0",
			"@angular/forms":                    "^17.0.0",
			"@angular/platform-browser":         "^17.0.0",
			"@angular/platform-browser-dynamic": "^17.0.0",
			"rxjs":                              "~7.8.0",
			"tslib":                             "^2.3.0",
			"zone.js":                           "~0.14.0",
		},
		"devDependencies": map[string]string{
			"@angular-devkit/build-angular": "^17.0.0",
			"@angular/cli":                  "^17.0.0",
			"@angular/compiler-cli":         "^17.0.0",
			"@types/jasmine":                "~5.1.0",
			"jasmine-core":                  "~5.1.0",
			"karma":                         "~6.4.0",
			"karma-chrome-launcher":         "~3.2.0",
			"karma-coverage":                "~2.2.0",
			"karma-jasmine":                 "~5.1.0",
			"karma-jasmine-html-reporter":   "~2.1.0",
			"typescript":                    "~5.2.0",
		},
	}

	if config.Routing {
		packageJSON["dependencies"].(map[string]string)["@angular/router"] = "^17.0.0"
	}

	if config.SSR {
		packageJSON["dependencies"].(map[string]string)["@angular/platform-server"] = "^17.0.0"
		packageJSON["dependencies"].(map[string]string)["@angular/ssr"] = "^17.0.0"
		packageJSON["dependencies"].(map[string]string)["express"] = "^4.18.0"
	}

	packageJSONPath := filepath.Join(config.Directory, "package.json")
	data, _ := json.MarshalIndent(packageJSON, "", "  ")
	if err := os.WriteFile(packageJSONPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, packageJSONPath)

	// angular.json
	angularJSON := map[string]interface{}{
		"$schema":        "./node_modules/@angular/cli/lib/config/schema.json",
		"version":        1,
		"newProjectRoot": "projects",
		"projects": map[string]interface{}{
			config.Name: map[string]interface{}{
				"projectType": "application",
				"root":        "",
				"sourceRoot":  "src",
				"prefix":      config.Prefix,
				"architect": map[string]interface{}{
					"build": map[string]interface{}{
						"builder": "@angular-devkit/build-angular:application",
						"options": map[string]interface{}{
							"outputPath": "dist/" + config.Name,
							"index":      "src/index.html",
							"browser":    "src/main.ts",
							"polyfills":  []string{"zone.js"},
							"tsConfig":   "tsconfig.app.json",
							"assets":     []string{"src/favicon.ico", "src/assets"},
							"styles":     []string{"src/styles." + config.Style},
							"scripts":    []interface{}{},
						},
						"configurations": map[string]interface{}{
							"production": map[string]interface{}{
								"budgets": []map[string]interface{}{
									{"type": "initial", "maximumWarning": "500kb", "maximumError": "1mb"},
									{"type": "anyComponentStyle", "maximumWarning": "2kb", "maximumError": "4kb"},
								},
								"outputHashing": "all",
							},
							"development": map[string]interface{}{
								"optimization":    false,
								"extractLicenses": false,
								"sourceMap":       true,
							},
						},
						"defaultConfiguration": "production",
					},
					"serve": map[string]interface{}{
						"builder": "@angular-devkit/build-angular:dev-server",
						"configurations": map[string]interface{}{
							"production": map[string]interface{}{
								"buildTarget": config.Name + ":build:production",
							},
							"development": map[string]interface{}{
								"buildTarget": config.Name + ":build:development",
							},
						},
						"defaultConfiguration": "development",
					},
					"test": map[string]interface{}{
						"builder": "@angular-devkit/build-angular:karma",
						"options": map[string]interface{}{
							"polyfills":   []string{"zone.js", "zone.js/testing"},
							"tsConfig":    "tsconfig.spec.json",
							"karmaConfig": "karma.conf.js",
							"assets":      []string{"src/favicon.ico", "src/assets"},
							"styles":      []string{"src/styles." + config.Style},
							"scripts":     []interface{}{},
						},
					},
				},
			},
		},
	}
	angularJSONPath := filepath.Join(config.Directory, "angular.json")
	data, _ = json.MarshalIndent(angularJSON, "", "  ")
	if err := os.WriteFile(angularJSONPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, angularJSONPath)

	// tsconfig.json
	tsConfig := map[string]interface{}{
		"compileOnSave": false,
		"compilerOptions": map[string]interface{}{
			"outDir":                             "./dist/out-tsc",
			"forceConsistentCasingInFileNames":   true,
			"strict":                             config.Strict,
			"noImplicitOverride":                 true,
			"noPropertyAccessFromIndexSignature": true,
			"noImplicitReturns":                  true,
			"noFallthroughCasesInSwitch":         true,
			"skipLibCheck":                       true,
			"esModuleInterop":                    true,
			"sourceMap":                          true,
			"declaration":                        false,
			"experimentalDecorators":             true,
			"moduleResolution":                   "bundler",
			"importHelpers":                      true,
			"target":                             "ES2022",
			"module":                             "ES2022",
			"useDefineForClassFields":            false,
			"lib":                                []string{"ES2022", "dom"},
		},
		"angularCompilerOptions": map[string]interface{}{
			"enableI18nLegacyMessageIdFormat": false,
			"strictInjectionParameters":       true,
			"strictInputAccessModifiers":      true,
			"strictTemplates":                 true,
		},
	}
	tsConfigPath := filepath.Join(config.Directory, "tsconfig.json")
	data, _ = json.MarshalIndent(tsConfig, "", "  ")
	if err := os.WriteFile(tsConfigPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, tsConfigPath)

	// tsconfig.app.json
	tsConfigApp := map[string]interface{}{
		"extends":         "./tsconfig.json",
		"compilerOptions": map[string]interface{}{"outDir": "./out-tsc/app", "types": []interface{}{}},
		"files":           []string{"src/main.ts"},
		"include":         []string{"src/**/*.d.ts"},
	}
	tsConfigAppPath := filepath.Join(config.Directory, "tsconfig.app.json")
	data, _ = json.MarshalIndent(tsConfigApp, "", "  ")
	if err := os.WriteFile(tsConfigAppPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, tsConfigAppPath)

	// tsconfig.spec.json
	tsConfigSpec := map[string]interface{}{
		"extends":         "./tsconfig.json",
		"compilerOptions": map[string]interface{}{"outDir": "./out-tsc/spec", "types": []string{"jasmine"}},
		"include":         []string{"src/**/*.spec.ts", "src/**/*.d.ts"},
	}
	tsConfigSpecPath := filepath.Join(config.Directory, "tsconfig.spec.json")
	data, _ = json.MarshalIndent(tsConfigSpec, "", "  ")
	if err := os.WriteFile(tsConfigSpecPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, tsConfigSpecPath)

	// src/main.ts (standalone)
	var mainContent string
	if config.Standalone {
		mainContent = `import { bootstrapApplication } from '@angular/platform-browser';
import { AppComponent } from './app/app.component';
import { appConfig } from './app/app.config';

bootstrapApplication(AppComponent, appConfig)
  .catch((err) => console.error(err));
`
	} else {
		mainContent = `import { platformBrowserDynamic } from '@angular/platform-browser-dynamic';
import { AppModule } from './app/app.module';

platformBrowserDynamic().bootstrapModule(AppModule)
  .catch(err => console.error(err));
`
	}
	mainPath := filepath.Join(config.Directory, "src", "main.ts")
	if err := os.WriteFile(mainPath, []byte(mainContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, mainPath)

	// src/index.html
	indexHTML := fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>%s</title>
  <base href="/">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <link rel="icon" type="image/x-icon" href="favicon.ico">
</head>
<body>
  <%s-root></%s-root>
</body>
</html>
`, config.Name, config.Prefix, config.Prefix)
	indexHTMLPath := filepath.Join(config.Directory, "src", "index.html")
	if err := os.WriteFile(indexHTMLPath, []byte(indexHTML), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, indexHTMLPath)

	// src/styles.scss
	stylesContent := `/* Global styles */
html, body {
  height: 100%;
}

body {
  margin: 0;
  font-family: Roboto, "Helvetica Neue", sans-serif;
}
`
	stylesPath := filepath.Join(config.Directory, "src", "styles."+config.Style)
	if err := os.WriteFile(stylesPath, []byte(stylesContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, stylesPath)

	// Generate app component
	if config.Standalone {
		files, err := generateStandaloneAppComponent(config)
		if err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, files...)
	} else {
		files, err := generateModuleAppComponent(config)
		if err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, files...)
	}

	// project.yaml
	projectConfig := map[string]interface{}{
		"name": config.Name,
		"type": "application",
		"tags": config.Tags,
		"tasks": map[string]interface{}{
			"build": map[string]interface{}{
				"command":   "npx",
				"args":      []string{"ng", "build"},
				"inputs":    []string{"src/**/*", "angular.json", "tsconfig*.json", "package.json"},
				"outputs":   []string{"dist"},
				"cache":     true,
				"dependsOn": []string{"^build"},
			},
			"serve": map[string]interface{}{
				"command": "npx",
				"args":    []string{"ng", "serve", "--port", "4200"},
			},
			"test": map[string]interface{}{
				"command": "npx",
				"args":    []string{"ng", "test", "--no-watch", "--browsers=ChromeHeadless"},
				"inputs":  []string{"src/**/*"},
				"cache":   true,
			},
			"lint": map[string]interface{}{
				"command": "npx",
				"args":    []string{"ng", "lint"},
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

	// karma.conf.js
	karmaConf := `module.exports = function (config) {
  config.set({
    basePath: '',
    frameworks: ['jasmine', '@angular-devkit/build-angular'],
    plugins: [
      require('karma-jasmine'),
      require('karma-chrome-launcher'),
      require('karma-jasmine-html-reporter'),
      require('karma-coverage'),
      require('@angular-devkit/build-angular/plugins/karma')
    ],
    client: {
      jasmine: {},
      clearContext: false
    },
    jasmineHtmlReporter: {
      suppressAll: true
    },
    coverageReporter: {
      dir: require('path').join(__dirname, './coverage/' + '` + config.Name + `'),
      subdir: '.',
      reporters: [
        { type: 'html' },
        { type: 'text-summary' }
      ]
    },
    reporters: ['progress', 'kjhtml'],
    browsers: ['Chrome'],
    restartOnFileChange: true
  });
};
`
	karmaPath := filepath.Join(config.Directory, "karma.conf.js")
	if err := os.WriteFile(karmaPath, []byte(karmaConf), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, karmaPath)

	// README.md
	readmeContent := fmt.Sprintf(`# %s

This Angular application was generated with [Monox](https://github.com/deadlock-labs/monox).

## Development server

Run the development server:

`+"```bash"+`
monox run serve --projects=%s
`+"```"+`

Navigate to http://localhost:4200/. The application will automatically reload on changes.

## Build

Build the project:

`+"```bash"+`
monox run build --projects=%s
`+"```"+`

## Testing

Run unit tests:

`+"```bash"+`
monox run test --projects=%s
`+"```"+`

## Features

- Angular 17+ with %s
- %s styling
%s
`, config.Name, config.Name, config.Name, config.Name,
		func() string {
			if config.Standalone {
				return "Standalone Components"
			}
			return "NgModules"
		}(),
		config.Style,
		func() string {
			features := ""
			if config.Routing {
				features += "- Angular Router\n"
			}
			if config.SSR {
				features += "- Server-Side Rendering (SSR)\n"
			}
			return features
		}())
	readmePath := filepath.Join(config.Directory, "README.md")
	if err := os.WriteFile(readmePath, []byte(readmeContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, readmePath)

	return createdFiles, nil
}

func generateStandaloneAppComponent(config AppConfig) ([]string, error) {
	var createdFiles []string

	// app.config.ts
	appConfig := `import { ApplicationConfig } from '@angular/core';
`
	if config.Routing {
		appConfig += `import { provideRouter } from '@angular/router';
import { routes } from './app.routes';
`
	}
	appConfig += `
export const appConfig: ApplicationConfig = {
  providers: [`
	if config.Routing {
		appConfig += `
    provideRouter(routes),`
	}
	appConfig += `
  ]
};
`
	appConfigPath := filepath.Join(config.Directory, "src", "app", "app.config.ts")
	if err := os.WriteFile(appConfigPath, []byte(appConfig), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, appConfigPath)

	// app.routes.ts
	if config.Routing {
		routes := `import { Routes } from '@angular/router';

export const routes: Routes = [];
`
		routesPath := filepath.Join(config.Directory, "src", "app", "app.routes.ts")
		if err := os.WriteFile(routesPath, []byte(routes), 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, routesPath)
	}

	// app.component.ts
	componentContent := fmt.Sprintf(`import { Component } from '@angular/core';
%s

@Component({
  selector: '%s-root',
  standalone: true,
  imports: [%s],
  templateUrl: './app.component.html',
  styleUrl: './app.component.%s'
})
export class AppComponent {
  title = '%s';
}
`,
		func() string {
			if config.Routing {
				return "import { RouterOutlet } from '@angular/router';"
			}
			return "import { CommonModule } from '@angular/common';"
		}(),
		config.Prefix,
		func() string {
			if config.Routing {
				return "RouterOutlet"
			}
			return "CommonModule"
		}(),
		config.Style,
		config.Name)
	componentPath := filepath.Join(config.Directory, "src", "app", "app.component.ts")
	if err := os.WriteFile(componentPath, []byte(componentContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, componentPath)

	// app.component.html
	htmlContent := fmt.Sprintf(`<div class="app-container">
  <h1>Welcome to {{ title }}!</h1>
%s
</div>
`, func() string {
		if config.Routing {
			return "  <router-outlet></router-outlet>"
		}
		return "  <p>Start editing to see some magic happen!</p>"
	}())
	htmlPath := filepath.Join(config.Directory, "src", "app", "app.component.html")
	if err := os.WriteFile(htmlPath, []byte(htmlContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, htmlPath)

	// app.component.scss
	styleContent := `.app-container {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 100vh;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  color: white;
  
  h1 {
    font-size: 3rem;
    margin-bottom: 1rem;
  }
}
`
	stylePath := filepath.Join(config.Directory, "src", "app", "app.component."+config.Style)
	if err := os.WriteFile(stylePath, []byte(styleContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, stylePath)

	// app.component.spec.ts
	specContent := fmt.Sprintf(`import { TestBed } from '@angular/core/testing';
import { AppComponent } from './app.component';

describe('AppComponent', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [AppComponent],
    }).compileComponents();
  });

  it('should create the app', () => {
    const fixture = TestBed.createComponent(AppComponent);
    const app = fixture.componentInstance;
    expect(app).toBeTruthy();
  });

  it('should have the correct title', () => {
    const fixture = TestBed.createComponent(AppComponent);
    const app = fixture.componentInstance;
    expect(app.title).toEqual('%s');
  });

  it('should render title', () => {
    const fixture = TestBed.createComponent(AppComponent);
    fixture.detectChanges();
    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.querySelector('h1')?.textContent).toContain('Welcome to %s!');
  });
});
`, config.Name, config.Name)
	specPath := filepath.Join(config.Directory, "src", "app", "app.component.spec.ts")
	if err := os.WriteFile(specPath, []byte(specContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, specPath)

	return createdFiles, nil
}

func generateModuleAppComponent(config AppConfig) ([]string, error) {
	var createdFiles []string

	// app.module.ts
	moduleContent := fmt.Sprintf(`import { NgModule } from '@angular/core';
import { BrowserModule } from '@angular/platform-browser';
%s
import { AppComponent } from './app.component';

@NgModule({
  declarations: [AppComponent],
  imports: [
    BrowserModule,
    %s
  ],
  providers: [],
  bootstrap: [AppComponent]
})
export class AppModule { }
`,
		func() string {
			if config.Routing {
				return "import { AppRoutingModule } from './app-routing.module';"
			}
			return ""
		}(),
		func() string {
			if config.Routing {
				return "AppRoutingModule"
			}
			return ""
		}())
	modulePath := filepath.Join(config.Directory, "src", "app", "app.module.ts")
	if err := os.WriteFile(modulePath, []byte(moduleContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, modulePath)

	// app-routing.module.ts
	if config.Routing {
		routingModule := `import { NgModule } from '@angular/core';
import { RouterModule, Routes } from '@angular/router';

const routes: Routes = [];

@NgModule({
  imports: [RouterModule.forRoot(routes)],
  exports: [RouterModule]
})
export class AppRoutingModule { }
`
		routingPath := filepath.Join(config.Directory, "src", "app", "app-routing.module.ts")
		if err := os.WriteFile(routingPath, []byte(routingModule), 0644); err != nil {
			return createdFiles, err
		}
		createdFiles = append(createdFiles, routingPath)
	}

	// app.component.ts
	componentContent := fmt.Sprintf(`import { Component } from '@angular/core';

@Component({
  selector: '%s-root',
  templateUrl: './app.component.html',
  styleUrls: ['./app.component.%s']
})
export class AppComponent {
  title = '%s';
}
`, config.Prefix, config.Style, config.Name)
	componentPath := filepath.Join(config.Directory, "src", "app", "app.component.ts")
	if err := os.WriteFile(componentPath, []byte(componentContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, componentPath)

	// app.component.html
	htmlContent := fmt.Sprintf(`<div class="app-container">
  <h1>Welcome to {{ title }}!</h1>
%s
</div>
`, func() string {
		if config.Routing {
			return "  <router-outlet></router-outlet>"
		}
		return "  <p>Start editing to see some magic happen!</p>"
	}())
	htmlPath := filepath.Join(config.Directory, "src", "app", "app.component.html")
	if err := os.WriteFile(htmlPath, []byte(htmlContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, htmlPath)

	// app.component.scss
	styleContent := `.app-container {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 100vh;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  color: white;
  
  h1 {
    font-size: 3rem;
    margin-bottom: 1rem;
  }
}
`
	stylePath := filepath.Join(config.Directory, "src", "app", "app.component."+config.Style)
	if err := os.WriteFile(stylePath, []byte(styleContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, stylePath)

	// app.component.spec.ts
	specContent := fmt.Sprintf(`import { TestBed } from '@angular/core/testing';
%s
import { AppComponent } from './app.component';

describe('AppComponent', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      %s
      declarations: [AppComponent],
    }).compileComponents();
  });

  it('should create the app', () => {
    const fixture = TestBed.createComponent(AppComponent);
    const app = fixture.componentInstance;
    expect(app).toBeTruthy();
  });

  it('should have as title "%s"', () => {
    const fixture = TestBed.createComponent(AppComponent);
    const app = fixture.componentInstance;
    expect(app.title).toEqual('%s');
  });

  it('should render title', () => {
    const fixture = TestBed.createComponent(AppComponent);
    fixture.detectChanges();
    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.querySelector('h1')?.textContent).toContain('Welcome to %s!');
  });
});
`,
		func() string {
			if config.Routing {
				return "import { RouterTestingModule } from '@angular/router/testing';"
			}
			return ""
		}(),
		func() string {
			if config.Routing {
				return "imports: [RouterTestingModule],"
			}
			return ""
		}(),
		config.Name, config.Name, config.Name)
	specPath := filepath.Join(config.Directory, "src", "app", "app.component.spec.ts")
	if err := os.WriteFile(specPath, []byte(specContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, specPath)

	return createdFiles, nil
}

// GenerateLib generates a new Angular library.
func GenerateLib(config LibConfig) ([]string, error) {
	if config.Name == "" {
		return nil, fmt.Errorf("name is required")
	}

	if config.Directory == "" {
		config.Directory = filepath.Join("libs", config.Name)
	}

	if config.Prefix == "" {
		config.Prefix = "lib"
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

	componentName := strings.ReplaceAll(config.Name, "-", "")
	componentName = titleCase(componentName)

	// package.json
	packageJSON := map[string]interface{}{
		"name":    fmt.Sprintf("@monox/%s", config.Name),
		"version": "0.0.1",
		"peerDependencies": map[string]string{
			"@angular/common": "^17.0.0",
			"@angular/core":   "^17.0.0",
		},
		"dependencies": map[string]string{
			"tslib": "^2.3.0",
		},
	}

	packageJSONPath := filepath.Join(config.Directory, "package.json")
	data, _ := json.MarshalIndent(packageJSON, "", "  ")
	if err := os.WriteFile(packageJSONPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, packageJSONPath)

	// ng-package.json (for ng-packagr)
	ngPackage := map[string]interface{}{
		"$schema": "./node_modules/ng-packagr/ng-package.schema.json",
		"dest":    "../../dist/" + config.Name,
		"lib": map[string]interface{}{
			"entryFile": "src/public-api.ts",
		},
	}
	ngPackagePath := filepath.Join(config.Directory, "ng-package.json")
	data, _ = json.MarshalIndent(ngPackage, "", "  ")
	if err := os.WriteFile(ngPackagePath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, ngPackagePath)

	// src/public-api.ts
	publicAPI := fmt.Sprintf(`export * from './lib/%s.component';
export * from './lib/%s.service';
`, config.Name, config.Name)
	publicAPIPath := filepath.Join(config.Directory, "src", "public-api.ts")
	if err := os.WriteFile(publicAPIPath, []byte(publicAPI), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, publicAPIPath)

	// src/lib/component.ts
	componentContent := fmt.Sprintf(`import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: '%s-%s',
  standalone: true,
  imports: [CommonModule],
  template: '<p>%s works!</p>',
  styles: []
})
export class %sComponent {}
`, config.Prefix, config.Name, config.Name, componentName)
	componentPath := filepath.Join(config.Directory, "src", "lib", config.Name+".component.ts")
	if err := os.WriteFile(componentPath, []byte(componentContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, componentPath)

	// src/lib/service.ts
	serviceContent := fmt.Sprintf(`import { Injectable } from '@angular/core';

@Injectable({
  providedIn: 'root'
})
export class %sService {
  constructor() { }
}
`, componentName)
	servicePath := filepath.Join(config.Directory, "src", "lib", config.Name+".service.ts")
	if err := os.WriteFile(servicePath, []byte(serviceContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, servicePath)

	// src/lib/component.spec.ts
	specContent := fmt.Sprintf(`import { ComponentFixture, TestBed } from '@angular/core/testing';
import { %sComponent } from './%s.component';

describe('%sComponent', () => {
  let component: %sComponent;
  let fixture: ComponentFixture<%sComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [%sComponent]
    }).compileComponents();

    fixture = TestBed.createComponent(%sComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
`, componentName, config.Name, componentName, componentName, componentName, componentName, componentName)
	specPath := filepath.Join(config.Directory, "src", "lib", config.Name+".component.spec.ts")
	if err := os.WriteFile(specPath, []byte(specContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, specPath)

	// tsconfig.lib.json
	tsConfig := map[string]interface{}{
		"extends": "../../tsconfig.json",
		"compilerOptions": map[string]interface{}{
			"outDir":         "../../out-tsc/lib",
			"declaration":    true,
			"declarationMap": true,
			"inlineSources":  true,
			"types":          []interface{}{},
		},
		"exclude": []string{"**/*.spec.ts"},
	}
	tsConfigPath := filepath.Join(config.Directory, "tsconfig.lib.json")
	data, _ = json.MarshalIndent(tsConfig, "", "  ")
	if err := os.WriteFile(tsConfigPath, data, 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, tsConfigPath)

	// project.yaml
	projectConfig := map[string]interface{}{
		"name": config.Name,
		"type": "library",
		"tags": config.Tags,
		"tasks": map[string]interface{}{
			"build": map[string]interface{}{
				"command": "npx",
				"args":    []string{"ng-packagr", "-p", "ng-package.json"},
				"inputs":  []string{"src/**/*", "ng-package.json", "package.json"},
				"outputs": []string{"../../dist/" + config.Name},
				"cache":   true,
			},
			"test": map[string]interface{}{
				"command": "npx",
				"args":    []string{"jest"},
				"inputs":  []string{"src/**/*"},
				"cache":   true,
			},
			"lint": map[string]interface{}{
				"command": "npx",
				"args":    []string{"eslint", "src"},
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

	// README.md
	readmeContent := fmt.Sprintf(`# %s

Angular library generated with [Monox](https://github.com/deadlock-labs/monox).

## Usage

`+"```typescript"+`
import { %sComponent } from '@monox/%s';

@Component({
  standalone: true,
  imports: [%sComponent],
  // ...
})
export class MyComponent {}
`+"```"+`

## Building

`+"```bash"+`
monox run build --projects=%s
`+"```"+`

## Testing

`+"```bash"+`
monox run test --projects=%s
`+"```"+`
`, config.Name, componentName, config.Name, componentName, config.Name, config.Name)
	readmePath := filepath.Join(config.Directory, "README.md")
	if err := os.WriteFile(readmePath, []byte(readmeContent), 0644); err != nil {
		return createdFiles, err
	}
	createdFiles = append(createdFiles, readmePath)

	return createdFiles, nil
}
