import * as vscode from 'vscode';
import { MonoxProjectsProvider, MonoxTasksProvider, MonoxAffectedProvider } from './providers';
import { MonoxRunner } from './runner';
import { GraphPanel } from './graph';
import { GeneratorPanel } from './generator';

let runner: MonoxRunner;
let projectsProvider: MonoxProjectsProvider;
let tasksProvider: MonoxTasksProvider;
let affectedProvider: MonoxAffectedProvider;

export function activate(context: vscode.ExtensionContext) {
    console.log('Monox extension activated');

    // Initialize runner
    runner = new MonoxRunner();

    // Initialize tree view providers
    projectsProvider = new MonoxProjectsProvider(runner);
    tasksProvider = new MonoxTasksProvider(runner);
    affectedProvider = new MonoxAffectedProvider(runner);

    // Register tree views
    vscode.window.registerTreeDataProvider('monoxProjects', projectsProvider);
    vscode.window.registerTreeDataProvider('monoxTasks', tasksProvider);
    vscode.window.registerTreeDataProvider('monoxAffected', affectedProvider);

    // Register commands
    context.subscriptions.push(
        vscode.commands.registerCommand('monox.run', async () => {
            const projects = await runner.listProjects();
            const project = await vscode.window.showQuickPick(
                projects.map(p => ({ label: p.name, description: p.path })),
                { placeHolder: 'Select a project' }
            );
            if (!project) return;

            const targets = await runner.getProjectTargets(project.label);
            const target = await vscode.window.showQuickPick(
                targets.map(t => ({ label: t.name, description: t.command })),
                { placeHolder: 'Select a target' }
            );
            if (!target) return;

            await runner.run(project.label, target.label);
        }),

        vscode.commands.registerCommand('monox.runAffected', async () => {
            const targets = ['build', 'test', 'lint', 'e2e'];
            const target = await vscode.window.showQuickPick(targets, {
                placeHolder: 'Select target to run on affected projects'
            });
            if (!target) return;

            await runner.runAffected(target);
        }),

        vscode.commands.registerCommand('monox.generate', async () => {
            GeneratorPanel.createOrShow(context.extensionUri, runner);
        }),

        vscode.commands.registerCommand('monox.graph', async () => {
            GraphPanel.createOrShow(context.extensionUri, runner);
        }),

        vscode.commands.registerCommand('monox.cache.clear', async () => {
            const confirm = await vscode.window.showWarningMessage(
                'Are you sure you want to clear the cache?',
                'Yes', 'No'
            );
            if (confirm === 'Yes') {
                await runner.clearCache();
                vscode.window.showInformationMessage('Cache cleared');
            }
        }),

        vscode.commands.registerCommand('monox.refreshProjects', () => {
            projectsProvider.refresh();
            tasksProvider.refresh();
            affectedProvider.refresh();
        }),

        vscode.commands.registerCommand('monox.lint', async () => {
            await runner.lint();
        }),

        vscode.commands.registerCommand('monox.migrate', async () => {
            await runner.migrate();
        })
    );

    // Watch for file changes
    const watcher = vscode.workspace.createFileSystemWatcher('**/{project,monox}.{json,yaml}');
    watcher.onDidChange(() => {
        if (vscode.workspace.getConfiguration('monox').get('autoRefresh')) {
            projectsProvider.refresh();
        }
    });
    context.subscriptions.push(watcher);

    // Show affected on save
    vscode.workspace.onDidSaveTextDocument(async (document) => {
        if (vscode.workspace.getConfiguration('monox').get('showAffectedOnSave')) {
            affectedProvider.refresh();
        }
    });

    // Register task provider
    context.subscriptions.push(
        vscode.tasks.registerTaskProvider('monox', {
            provideTasks: async () => {
                const projects = await runner.listProjects();
                const tasks: vscode.Task[] = [];

                for (const project of projects) {
                    const targets = await runner.getProjectTargets(project.name);
                    for (const target of targets) {
                        const task = new vscode.Task(
                            { type: 'monox', project: project.name, target: target.name },
                            vscode.TaskScope.Workspace,
                            `${project.name}:${target.name}`,
                            'monox',
                            new vscode.ShellExecution(`monox run ${target.name} --project ${project.name}`)
                        );
                        tasks.push(task);
                    }
                }

                return tasks;
            },
            resolveTask: (task) => {
                return task;
            }
        })
    );

    // Status bar item
    const statusBar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 100);
    statusBar.text = '$(package) Monox';
    statusBar.command = 'monox.run';
    statusBar.tooltip = 'Click to run a monox task';
    statusBar.show();
    context.subscriptions.push(statusBar);
}

export function deactivate() {
    // Clean up
}
