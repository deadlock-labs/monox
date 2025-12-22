// Package cli provides the graph command for monox.
package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/graph"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/spf13/cobra"
)

var (
	graphJSON  bool
	graphDot   bool
	graphFocus string
	graphTasks bool
)

var graphCmd = &cobra.Command{
	Use:   "graph",
	Short: "Visualize the project dependency graph",
	Long: `Display the project dependency graph in various formats.

Examples:
  monox graph
  monox graph --json
  monox graph --dot > graph.dot
  monox graph --focus=api
  monox graph --tasks`,
	RunE: runGraph,
}

func init() {
	graphCmd.Flags().BoolVar(&graphJSON, "json", false, "Output as JSON")
	graphCmd.Flags().BoolVar(&graphDot, "dot", false, "Output as DOT format (for Graphviz)")
	graphCmd.Flags().StringVar(&graphFocus, "focus", "", "Focus on a specific project and its dependencies")
	graphCmd.Flags().BoolVar(&graphTasks, "tasks", false, "Show task dependencies instead of project dependencies")
}

func runGraph(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(GetWorkspaceRoot())
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	projectGraph, err := graph.BuildFromWorkspace(ws.Projects)
	if err != nil {
		return fmt.Errorf("failed to build project graph: %w", err)
	}

	if graphFocus != "" {
		projectGraph = projectGraph.Subgraph(graphFocus, true)
	}

	if graphJSON {
		return printGraphJSON(projectGraph)
	}

	if graphDot {
		return printGraphDOT(projectGraph, ws.Config.Name)
	}

	return printGraphText(projectGraph)
}

func printGraphJSON(g *graph.ProjectGraph) error {
	type Node struct {
		Name         string   `json:"name"`
		Path         string   `json:"path"`
		Language     string   `json:"language,omitempty"`
		Dependencies []string `json:"dependencies,omitempty"`
	}

	type GraphOutput struct {
		Nodes []Node `json:"nodes"`
	}

	output := GraphOutput{
		Nodes: make([]Node, 0),
	}

	for _, p := range g.Projects() {
		node := Node{
			Name:         p.Name,
			Path:         p.Path,
			Language:     p.Language,
			Dependencies: g.GetDependencies(p.Name),
		}
		output.Nodes = append(output.Nodes, node)
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return err
	}

	fmt.Println(string(data))
	return nil
}

func printGraphDOT(g *graph.ProjectGraph, name string) error {
	fmt.Printf("digraph %q {\n", name)
	fmt.Println("  rankdir=TB;")
	fmt.Println("  node [shape=box, style=rounded];")
	fmt.Println()

	colors := map[string]string{
		"go":     "#00ADD8",
		"python": "#3776AB",
		"":       "#808080",
	}

	for _, p := range g.Projects() {
		color := colors[p.Language]
		if color == "" {
			color = colors[""]
		}
		fmt.Printf("  %q [label=%q, color=%q];\n", p.Name, fmt.Sprintf("%s\\n(%s)", p.Name, p.Path), color)
	}

	fmt.Println()

	for _, p := range g.Projects() {
		for _, dep := range g.GetDependencies(p.Name) {
			fmt.Printf("  %q -> %q;\n", p.Name, dep)
		}
	}

	fmt.Println("}")
	return nil
}

func printGraphText(g *graph.ProjectGraph) error {
	titleStyle := lipgloss.NewStyle().Bold(true)
	projectStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	depStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	arrowStyle := lipgloss.NewStyle().Faint(true)

	fmt.Println(titleStyle.Render("Project Dependency Graph"))
	fmt.Println()

	sorted, err := g.TopologicalSort()
	if err != nil {
		cycles := g.DetectCycles()
		if len(cycles) > 0 {
			fmt.Println(lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render("Warning: Circular dependencies detected!"))
			for _, cycle := range cycles {
				fmt.Printf("  %s\n", strings.Join(cycle, " → "))
			}
			fmt.Println()
		}
	}

	if sorted != nil {
		for _, name := range sorted {
			p, _ := g.GetProject(name)
			deps := g.GetDependencies(name)

			line := projectStyle.Render(name)
			if p != nil && p.Language != "" {
				line += fmt.Sprintf(" (%s)", p.Language)
			}

			if len(deps) > 0 {
				line += " " + arrowStyle.Render("→") + " "
				depNames := make([]string, len(deps))
				for i, d := range deps {
					depNames[i] = depStyle.Render(d)
				}
				line += strings.Join(depNames, ", ")
			}

			fmt.Println("  " + line)
		}
	} else {
		for _, p := range g.Projects() {
			deps := g.GetDependencies(p.Name)

			line := projectStyle.Render(p.Name)
			if p.Language != "" {
				line += fmt.Sprintf(" (%s)", p.Language)
			}

			if len(deps) > 0 {
				line += " " + arrowStyle.Render("→") + " "
				depNames := make([]string, len(deps))
				for i, d := range deps {
					depNames[i] = depStyle.Render(d)
				}
				line += strings.Join(depNames, ", ")
			}

			fmt.Println("  " + line)
		}
	}

	fmt.Println()
	fmt.Printf("Total: %d project(s)\n", g.Size())

	return nil
}
