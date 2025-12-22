import * as vscode from 'vscode';
import { MonoxRunner, Project, Target } from './runner';

export class MonoxProjectsProvider implements vscode.TreeDataProvider<ProjectItem> {
    private _onDidChangeTreeData = new vscode.EventEmitter<ProjectItem | undefined | null | void>();
    readonly onDidChangeTreeData = this._onDidChangeTreeData.event;

    constructor(private runner: MonoxRunner) {}

    refresh(): void {
        this._onDidChangeTreeData.fire();
    }

    getTreeItem(element: ProjectItem): vscode.TreeItem {
        return element;
    }

    async getChildren(element?: ProjectItem): Promise<ProjectItem[]> {
        if (!element) {
            const projects = await this.runner.listProjects();
            return projects.map(p => new ProjectItem(
                p.name,
                p.path,
                p.language,
                p.tags,
                vscode.TreeItemCollapsibleState.Collapsed
            ));
        }

        // Show targets for a project
        const targets = await this.runner.getProjectTargets(element.name);
        return targets.map(t => new ProjectItem(
            t.name,
            t.command,
            'target',
            [],
            vscode.TreeItemCollapsibleState.None
        ));
    }
}

class ProjectItem extends vscode.TreeItem {
    constructor(
        public readonly name: string,
        public readonly path: string,
        public readonly language: string,
        public readonly tags: string[],
        public readonly collapsibleState: vscode.TreeItemCollapsibleState
    ) {
        super(name, collapsibleState);
        
        this.tooltip = `${name} (${path})`;
        this.description = language;

        if (language === 'target') {
            this.iconPath = new vscode.ThemeIcon('play');
            this.command = {
                command: 'monox.run',
                title: 'Run',
                arguments: [this]
            };
        } else {
            this.iconPath = this.getIconForLanguage(language);
        }

        this.contextValue = language === 'target' ? 'target' : 'project';
    }

    private getIconForLanguage(lang: string): vscode.ThemeIcon {
        switch (lang) {
            case 'go':
                return new vscode.ThemeIcon('code');
            case 'python':
                return new vscode.ThemeIcon('snake');
            case 'typescript':
            case 'javascript':
                return new vscode.ThemeIcon('symbol-class');
            default:
                return new vscode.ThemeIcon('package');
        }
    }
}

export class MonoxTasksProvider implements vscode.TreeDataProvider<TaskItem> {
    private _onDidChangeTreeData = new vscode.EventEmitter<TaskItem | undefined | null | void>();
    readonly onDidChangeTreeData = this._onDidChangeTreeData.event;

    constructor(private runner: MonoxRunner) {}

    refresh(): void {
        this._onDidChangeTreeData.fire();
    }

    getTreeItem(element: TaskItem): vscode.TreeItem {
        return element;
    }

    async getChildren(element?: TaskItem): Promise<TaskItem[]> {
        if (element) return [];

        // Group by common targets
        const projects = await this.runner.listProjects();
        const targetMap = new Map<string, string[]>();

        for (const project of projects) {
            const targets = await this.runner.getProjectTargets(project.name);
            for (const target of targets) {
                const list = targetMap.get(target.name) || [];
                list.push(project.name);
                targetMap.set(target.name, list);
            }
        }

        return Array.from(targetMap.entries()).map(([name, projects]) => 
            new TaskItem(name, projects)
        );
    }
}

class TaskItem extends vscode.TreeItem {
    constructor(
        public readonly name: string,
        public readonly projects: string[]
    ) {
        super(name, vscode.TreeItemCollapsibleState.None);
        
        this.tooltip = `Run ${name} on ${projects.length} project(s)`;
        this.description = `${projects.length} projects`;
        this.iconPath = new vscode.ThemeIcon('play-circle');
        
        this.command = {
            command: 'monox.runAffected',
            title: 'Run',
            arguments: [name]
        };
    }
}

export class MonoxAffectedProvider implements vscode.TreeDataProvider<AffectedItem> {
    private _onDidChangeTreeData = new vscode.EventEmitter<AffectedItem | undefined | null | void>();
    readonly onDidChangeTreeData = this._onDidChangeTreeData.event;

    constructor(private runner: MonoxRunner) {}

    refresh(): void {
        this._onDidChangeTreeData.fire();
    }

    getTreeItem(element: AffectedItem): vscode.TreeItem {
        return element;
    }

    async getChildren(element?: AffectedItem): Promise<AffectedItem[]> {
        if (element) return [];

        const affected = await this.runner.getAffected();
        return affected.map(name => new AffectedItem(name));
    }
}

class AffectedItem extends vscode.TreeItem {
    constructor(public readonly name: string) {
        super(name, vscode.TreeItemCollapsibleState.None);
        
        this.tooltip = `Affected project: ${name}`;
        this.iconPath = new vscode.ThemeIcon('warning');
        
        this.command = {
            command: 'monox.run',
            title: 'Run',
            arguments: [{ name }]
        };
    }
}
