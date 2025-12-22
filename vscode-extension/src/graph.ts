import * as vscode from 'vscode';
import { MonoxRunner } from './runner';

export class GraphPanel {
    public static currentPanel: GraphPanel | undefined;
    private readonly _panel: vscode.WebviewPanel;
    private readonly _extensionUri: vscode.Uri;
    private _runner: MonoxRunner;
    private _disposables: vscode.Disposable[] = [];

    public static createOrShow(extensionUri: vscode.Uri, runner: MonoxRunner) {
        const column = vscode.window.activeTextEditor
            ? vscode.window.activeTextEditor.viewColumn
            : undefined;

        if (GraphPanel.currentPanel) {
            GraphPanel.currentPanel._panel.reveal(column);
            return;
        }

        const panel = vscode.window.createWebviewPanel(
            'monoxGraph',
            'Monox Project Graph',
            column || vscode.ViewColumn.One,
            {
                enableScripts: true,
                retainContextWhenHidden: true
            }
        );

        GraphPanel.currentPanel = new GraphPanel(panel, extensionUri, runner);
    }

    private constructor(panel: vscode.WebviewPanel, extensionUri: vscode.Uri, runner: MonoxRunner) {
        this._panel = panel;
        this._extensionUri = extensionUri;
        this._runner = runner;

        this._update();

        this._panel.onDidDispose(() => this.dispose(), null, this._disposables);
        this._panel.webview.onDidReceiveMessage(
            message => {
                switch (message.command) {
                    case 'run':
                        this._runner.run(message.project, message.target);
                        return;
                    case 'refresh':
                        this._update();
                        return;
                }
            },
            null,
            this._disposables
        );
    }

    public dispose() {
        GraphPanel.currentPanel = undefined;
        this._panel.dispose();
        while (this._disposables.length) {
            const d = this._disposables.pop();
            if (d) d.dispose();
        }
    }

    private async _update() {
        const graph = await this._runner.getGraph();
        this._panel.webview.html = this._getHtmlForWebview(graph);
    }

    private _getHtmlForWebview(graph: any): string {
        return `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Monox Project Graph</title>
    <style>
        body {
            margin: 0;
            padding: 0;
            background: var(--vscode-editor-background);
            color: var(--vscode-editor-foreground);
            font-family: var(--vscode-font-family);
        }
        #graph {
            width: 100vw;
            height: 100vh;
        }
        .node {
            cursor: pointer;
        }
        .node rect {
            fill: var(--vscode-button-background);
            stroke: var(--vscode-button-border);
            stroke-width: 2px;
            rx: 5px;
        }
        .node:hover rect {
            fill: var(--vscode-button-hoverBackground);
        }
        .node text {
            fill: var(--vscode-button-foreground);
            font-size: 12px;
        }
        .edge {
            stroke: var(--vscode-editorLineNumber-foreground);
            stroke-width: 2px;
            fill: none;
            marker-end: url(#arrowhead);
        }
        .affected rect {
            fill: var(--vscode-inputValidation-warningBackground);
            stroke: var(--vscode-inputValidation-warningBorder);
        }
        .toolbar {
            position: fixed;
            top: 10px;
            right: 10px;
            display: flex;
            gap: 8px;
            z-index: 100;
        }
        button {
            background: var(--vscode-button-background);
            color: var(--vscode-button-foreground);
            border: none;
            padding: 8px 16px;
            cursor: pointer;
            border-radius: 4px;
        }
        button:hover {
            background: var(--vscode-button-hoverBackground);
        }
        .legend {
            position: fixed;
            bottom: 10px;
            left: 10px;
            background: var(--vscode-sideBar-background);
            padding: 10px;
            border-radius: 4px;
        }
        .legend-item {
            display: flex;
            align-items: center;
            gap: 8px;
            margin: 4px 0;
        }
        .legend-color {
            width: 16px;
            height: 16px;
            border-radius: 3px;
        }
    </style>
</head>
<body>
    <div class="toolbar">
        <button onclick="zoomIn()">Zoom In</button>
        <button onclick="zoomOut()">Zoom Out</button>
        <button onclick="resetZoom()">Reset</button>
        <button onclick="refresh()">Refresh</button>
    </div>
    
    <div class="legend">
        <div class="legend-item">
            <div class="legend-color" style="background: var(--vscode-button-background)"></div>
            <span>Project</span>
        </div>
        <div class="legend-item">
            <div class="legend-color" style="background: var(--vscode-inputValidation-warningBackground)"></div>
            <span>Affected</span>
        </div>
    </div>

    <svg id="graph">
        <defs>
            <marker id="arrowhead" markerWidth="10" markerHeight="7" refX="9" refY="3.5" orient="auto">
                <polygon points="0 0, 10 3.5, 0 7" fill="var(--vscode-editorLineNumber-foreground)" />
            </marker>
        </defs>
        <g id="viewport"></g>
    </svg>

    <script>
        const vscode = acquireVsCodeApi();
        const graph = ${JSON.stringify(graph)};
        
        let scale = 1;
        let translateX = 0;
        let translateY = 0;

        function render() {
            const viewport = document.getElementById('viewport');
            viewport.innerHTML = '';
            
            const nodes = graph.nodes || [];
            const edges = graph.edges || [];
            
            // Simple layout
            const nodeWidth = 120;
            const nodeHeight = 40;
            const levelHeight = 100;
            const nodeSpacing = 150;
            
            // Calculate positions
            const positions = {};
            const levels = {};
            
            // Assign levels based on dependencies
            function getLevel(node, visited = new Set()) {
                if (visited.has(node)) return 0;
                visited.add(node);
                
                const deps = edges.filter(e => e.target === node).map(e => e.source);
                if (deps.length === 0) return 0;
                
                return Math.max(...deps.map(d => getLevel(d, visited))) + 1;
            }
            
            nodes.forEach(node => {
                const level = getLevel(node.id);
                if (!levels[level]) levels[level] = [];
                levels[level].push(node);
            });
            
            // Position nodes
            Object.entries(levels).forEach(([level, levelNodes]) => {
                const y = parseInt(level) * levelHeight + 50;
                levelNodes.forEach((node, i) => {
                    const x = (i - (levelNodes.length - 1) / 2) * nodeSpacing + 400;
                    positions[node.id] = { x, y };
                });
            });
            
            // Draw edges
            edges.forEach(edge => {
                const source = positions[edge.source];
                const target = positions[edge.target];
                if (!source || !target) return;
                
                const line = document.createElementNS('http://www.w3.org/2000/svg', 'path');
                const midY = (source.y + target.y) / 2;
                line.setAttribute('d', \`M\${source.x},\${source.y + nodeHeight/2} 
                    C\${source.x},\${midY} \${target.x},\${midY} 
                    \${target.x},\${target.y - nodeHeight/2}\`);
                line.setAttribute('class', 'edge');
                viewport.appendChild(line);
            });
            
            // Draw nodes
            nodes.forEach(node => {
                const pos = positions[node.id];
                if (!pos) return;
                
                const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
                g.setAttribute('class', 'node' + (node.affected ? ' affected' : ''));
                g.setAttribute('transform', \`translate(\${pos.x - nodeWidth/2}, \${pos.y - nodeHeight/2})\`);
                
                const rect = document.createElementNS('http://www.w3.org/2000/svg', 'rect');
                rect.setAttribute('width', nodeWidth);
                rect.setAttribute('height', nodeHeight);
                
                const text = document.createElementNS('http://www.w3.org/2000/svg', 'text');
                text.setAttribute('x', nodeWidth / 2);
                text.setAttribute('y', nodeHeight / 2 + 4);
                text.setAttribute('text-anchor', 'middle');
                text.textContent = node.name || node.id;
                
                g.appendChild(rect);
                g.appendChild(text);
                
                g.onclick = () => {
                    vscode.postMessage({ command: 'run', project: node.id, target: 'build' });
                };
                
                viewport.appendChild(g);
            });
            
            updateTransform();
        }
        
        function updateTransform() {
            const viewport = document.getElementById('viewport');
            viewport.setAttribute('transform', \`translate(\${translateX}, \${translateY}) scale(\${scale})\`);
        }
        
        function zoomIn() {
            scale *= 1.2;
            updateTransform();
        }
        
        function zoomOut() {
            scale /= 1.2;
            updateTransform();
        }
        
        function resetZoom() {
            scale = 1;
            translateX = 0;
            translateY = 0;
            updateTransform();
        }
        
        function refresh() {
            vscode.postMessage({ command: 'refresh' });
        }
        
        // Pan with mouse drag
        let isDragging = false;
        let lastX, lastY;
        
        document.getElementById('graph').addEventListener('mousedown', e => {
            isDragging = true;
            lastX = e.clientX;
            lastY = e.clientY;
        });
        
        document.addEventListener('mousemove', e => {
            if (!isDragging) return;
            translateX += e.clientX - lastX;
            translateY += e.clientY - lastY;
            lastX = e.clientX;
            lastY = e.clientY;
            updateTransform();
        });
        
        document.addEventListener('mouseup', () => {
            isDragging = false;
        });
        
        // Zoom with scroll
        document.getElementById('graph').addEventListener('wheel', e => {
            e.preventDefault();
            if (e.deltaY < 0) {
                zoomIn();
            } else {
                zoomOut();
            }
        });
        
        render();
    </script>
</body>
</html>`;
    }
}
