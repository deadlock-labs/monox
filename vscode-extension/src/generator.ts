import * as vscode from 'vscode';
import { MonoxRunner } from './runner';

export class GeneratorPanel {
    public static currentPanel: GeneratorPanel | undefined;
    private readonly _panel: vscode.WebviewPanel;
    private readonly _extensionUri: vscode.Uri;
    private _runner: MonoxRunner;
    private _disposables: vscode.Disposable[] = [];

    public static createOrShow(extensionUri: vscode.Uri, runner: MonoxRunner) {
        const column = vscode.window.activeTextEditor
            ? vscode.window.activeTextEditor.viewColumn
            : undefined;

        if (GeneratorPanel.currentPanel) {
            GeneratorPanel.currentPanel._panel.reveal(column);
            return;
        }

        const panel = vscode.window.createWebviewPanel(
            'monoxGenerator',
            'Monox Generator',
            column || vscode.ViewColumn.One,
            {
                enableScripts: true,
                retainContextWhenHidden: true
            }
        );

        GeneratorPanel.currentPanel = new GeneratorPanel(panel, extensionUri, runner);
    }

    private constructor(panel: vscode.WebviewPanel, extensionUri: vscode.Uri, runner: MonoxRunner) {
        this._panel = panel;
        this._extensionUri = extensionUri;
        this._runner = runner;

        this._update();

        this._panel.onDidDispose(() => this.dispose(), null, this._disposables);
        this._panel.webview.onDidReceiveMessage(
            async message => {
                switch (message.command) {
                    case 'generate':
                        await this._runner.generate(message.generator, message.options);
                        vscode.window.showInformationMessage(`Generated ${message.generator}`);
                        return;
                }
            },
            null,
            this._disposables
        );
    }

    public dispose() {
        GeneratorPanel.currentPanel = undefined;
        this._panel.dispose();
        while (this._disposables.length) {
            const d = this._disposables.pop();
            if (d) d.dispose();
        }
    }

    private async _update() {
        const generators = await this._runner.getGenerators();
        this._panel.webview.html = this._getHtmlForWebview(generators);
    }

    private _getHtmlForWebview(generators: any[]): string {
        // Built-in generators if none returned
        if (!generators || generators.length === 0) {
            generators = [
                { name: 'go:app', description: 'Generate a Go application' },
                { name: 'go:lib', description: 'Generate a Go library' },
                { name: 'python:app', description: 'Generate a Python application' },
                { name: 'python:lib', description: 'Generate a Python library' }
            ];
        }

        return `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Monox Generator</title>
    <style>
        body {
            padding: 20px;
            background: var(--vscode-editor-background);
            color: var(--vscode-editor-foreground);
            font-family: var(--vscode-font-family);
        }
        h1 {
            margin-bottom: 20px;
        }
        .generator-list {
            display: grid;
            grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
            gap: 16px;
            margin-bottom: 30px;
        }
        .generator-card {
            background: var(--vscode-sideBar-background);
            border: 1px solid var(--vscode-sideBar-border);
            border-radius: 8px;
            padding: 16px;
            cursor: pointer;
            transition: all 0.2s;
        }
        .generator-card:hover {
            border-color: var(--vscode-focusBorder);
            transform: translateY(-2px);
        }
        .generator-card.selected {
            border-color: var(--vscode-focusBorder);
            background: var(--vscode-list-activeSelectionBackground);
        }
        .generator-name {
            font-weight: bold;
            font-size: 14px;
            margin-bottom: 8px;
        }
        .generator-desc {
            font-size: 12px;
            color: var(--vscode-descriptionForeground);
        }
        .form-group {
            margin-bottom: 16px;
        }
        label {
            display: block;
            margin-bottom: 6px;
            font-weight: 500;
        }
        input, select {
            width: 100%;
            padding: 8px 12px;
            background: var(--vscode-input-background);
            color: var(--vscode-input-foreground);
            border: 1px solid var(--vscode-input-border);
            border-radius: 4px;
            font-size: 14px;
        }
        input:focus, select:focus {
            outline: none;
            border-color: var(--vscode-focusBorder);
        }
        button {
            background: var(--vscode-button-background);
            color: var(--vscode-button-foreground);
            border: none;
            padding: 10px 20px;
            border-radius: 4px;
            cursor: pointer;
            font-size: 14px;
        }
        button:hover {
            background: var(--vscode-button-hoverBackground);
        }
        button:disabled {
            opacity: 0.5;
            cursor: not-allowed;
        }
        .options-panel {
            margin-top: 20px;
            padding: 20px;
            background: var(--vscode-sideBar-background);
            border-radius: 8px;
            display: none;
        }
        .options-panel.visible {
            display: block;
        }
    </style>
</head>
<body>
    <h1>🚀 Monox Generator</h1>
    
    <h2>Select a Generator</h2>
    <div class="generator-list">
        ${generators.map(g => `
            <div class="generator-card" data-generator="${g.name}">
                <div class="generator-name">${g.name}</div>
                <div class="generator-desc">${g.description}</div>
            </div>
        `).join('')}
    </div>
    
    <div id="options-panel" class="options-panel">
        <h2>Options</h2>
        <div class="form-group">
            <label for="name">Project Name</label>
            <input type="text" id="name" placeholder="my-project" />
        </div>
        <div class="form-group">
            <label for="directory">Directory</label>
            <input type="text" id="directory" placeholder="apps/my-project" />
        </div>
        <div class="form-group">
            <label for="tags">Tags (comma-separated)</label>
            <input type="text" id="tags" placeholder="frontend, app" />
        </div>
        <button id="generate-btn" disabled>Generate</button>
    </div>

    <script>
        const vscode = acquireVsCodeApi();
        let selectedGenerator = null;
        
        document.querySelectorAll('.generator-card').forEach(card => {
            card.addEventListener('click', () => {
                document.querySelectorAll('.generator-card').forEach(c => 
                    c.classList.remove('selected'));
                card.classList.add('selected');
                selectedGenerator = card.dataset.generator;
                
                document.getElementById('options-panel').classList.add('visible');
                document.getElementById('generate-btn').disabled = false;
                
                // Auto-fill directory based on generator type
                const name = document.getElementById('name').value || 'my-project';
                if (selectedGenerator.includes('app')) {
                    document.getElementById('directory').value = 'apps/' + name;
                } else {
                    document.getElementById('directory').value = 'libs/' + name;
                }
            });
        });
        
        document.getElementById('name').addEventListener('input', e => {
            const name = e.target.value;
            if (selectedGenerator) {
                if (selectedGenerator.includes('app')) {
                    document.getElementById('directory').value = 'apps/' + name;
                } else {
                    document.getElementById('directory').value = 'libs/' + name;
                }
            }
        });
        
        document.getElementById('generate-btn').addEventListener('click', () => {
            if (!selectedGenerator) return;
            
            const name = document.getElementById('name').value;
            const directory = document.getElementById('directory').value;
            const tags = document.getElementById('tags').value;
            
            if (!name) {
                alert('Please enter a project name');
                return;
            }
            
            vscode.postMessage({
                command: 'generate',
                generator: selectedGenerator,
                options: { name, directory, tags }
            });
        });
    </script>
</body>
</html>`;
    }
}
