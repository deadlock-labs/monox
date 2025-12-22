import * as vscode from 'vscode';
import * as cp from 'child_process';
import * as path from 'path';

export interface Project {
    name: string;
    path: string;
    language: string;
    tags: string[];
}

export interface Target {
    name: string;
    command: string;
    inputs: string[];
    outputs: string[];
}

export class MonoxRunner {
    private outputChannel: vscode.OutputChannel;
    private terminal: vscode.Terminal | undefined;

    constructor() {
        this.outputChannel = vscode.window.createOutputChannel('Monox');
    }

    private getMonoxPath(): string {
        return vscode.workspace.getConfiguration('monox').get('path', 'monox');
    }

    private getWorkspaceRoot(): string {
        return vscode.workspace.workspaceFolders?.[0]?.uri.fsPath || '.';
    }

    async listProjects(): Promise<Project[]> {
        try {
            const result = await this.exec(['list', '--json']);
            return JSON.parse(result);
        } catch (e) {
            return [];
        }
    }

    async getProjectTargets(projectName: string): Promise<Target[]> {
        try {
            const result = await this.exec(['list', '--project', projectName, '--json']);
            const project = JSON.parse(result);
            return project.targets || [];
        } catch (e) {
            return [];
        }
    }

    async getAffected(): Promise<string[]> {
        try {
            const result = await this.exec(['affected', '--plain']);
            return result.trim().split('\n').filter(Boolean);
        } catch (e) {
            return [];
        }
    }

    async run(project: string, target: string, args: string[] = []): Promise<void> {
        const terminal = this.getOrCreateTerminal();
        terminal.show();
        terminal.sendText(`${this.getMonoxPath()} run ${target} --project ${project} ${args.join(' ')}`);
    }

    async runAffected(target: string): Promise<void> {
        const terminal = this.getOrCreateTerminal();
        terminal.show();
        terminal.sendText(`${this.getMonoxPath()} run ${target} --affected`);
    }

    async clearCache(): Promise<void> {
        await this.exec(['cache', 'clean']);
    }

    async lint(): Promise<void> {
        const terminal = this.getOrCreateTerminal();
        terminal.show();
        terminal.sendText(`${this.getMonoxPath()} lint`);
    }

    async migrate(): Promise<void> {
        const terminal = this.getOrCreateTerminal();
        terminal.show();
        terminal.sendText(`${this.getMonoxPath()} migrate check`);
    }

    async getGraph(): Promise<any> {
        try {
            const result = await this.exec(['graph', '--json']);
            return JSON.parse(result);
        } catch (e) {
            return { nodes: [], edges: [] };
        }
    }

    async getGenerators(): Promise<any[]> {
        try {
            const result = await this.exec(['generate', '--list', '--json']);
            return JSON.parse(result);
        } catch (e) {
            return [];
        }
    }

    async generate(generator: string, options: Record<string, any>): Promise<void> {
        const args = ['generate', generator];
        for (const [key, value] of Object.entries(options)) {
            args.push(`--${key}`, String(value));
        }
        
        const terminal = this.getOrCreateTerminal();
        terminal.show();
        terminal.sendText(`${this.getMonoxPath()} ${args.join(' ')}`);
    }

    private getOrCreateTerminal(): vscode.Terminal {
        if (!this.terminal || this.terminal.exitStatus !== undefined) {
            this.terminal = vscode.window.createTerminal('Monox');
        }
        return this.terminal;
    }

    private exec(args: string[]): Promise<string> {
        return new Promise((resolve, reject) => {
            const process = cp.spawn(this.getMonoxPath(), args, {
                cwd: this.getWorkspaceRoot(),
                shell: true
            });

            let stdout = '';
            let stderr = '';

            process.stdout.on('data', (data) => {
                stdout += data.toString();
            });

            process.stderr.on('data', (data) => {
                stderr += data.toString();
                this.outputChannel.append(data.toString());
            });

            process.on('close', (code) => {
                if (code === 0) {
                    resolve(stdout);
                } else {
                    reject(new Error(stderr || `Process exited with code ${code}`));
                }
            });

            process.on('error', (err) => {
                reject(err);
            });
        });
    }
}
