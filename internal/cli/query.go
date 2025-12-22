// Package cli provides the query command for monox.
package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/graph"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/spf13/cobra"
)

var (
	queryOutput string
)

var queryCmd = &cobra.Command{
	Use:   "query <expression>",
	Short: "Query the project dependency graph",
	Long: `Query the project dependency graph using expressions.

Similar to Bazel's query language, this allows you to explore
dependencies, reverse dependencies, and project relationships.

Expressions:
  deps(project)      - All dependencies of a project
  rdeps(project)     - All reverse dependencies (dependents)
  allpaths(a, b)     - All paths from a to b
  somepath(a, b)     - One path from a to b
  kind(type, set)    - Filter by type (app, lib)
  filter(pattern)    - Filter by name pattern
  //...              - All projects
  - (set difference)
  + (set union)
  ^ (set intersection)

Examples:
  monox query "deps(api)"
  monox query "rdeps(utils)"
  monox query "kind(lib, //...)"
  monox query "deps(api) - deps(web)"
  monox query "allpaths(api, core)"`,
	Args: cobra.ExactArgs(1),
	RunE: runQuery,
}

func init() {
	queryCmd.Flags().StringVarP(&queryOutput, "output", "o", "label", "Output format: label, json, graph")

	rootCmd.AddCommand(queryCmd)
}

func runQuery(cmd *cobra.Command, args []string) error {
	expr := args[0]

	ws, err := workspace.Discover(".")
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	// Build project graph
	pg, err := graph.BuildFromWorkspace(ws.Projects)
	if err != nil {
		return fmt.Errorf("failed to build project graph: %w", err)
	}

	// Parse and evaluate query
	result, err := evaluateQuery(expr, ws, pg)
	if err != nil {
		return fmt.Errorf("query error: %w", err)
	}

	// Output results
	switch queryOutput {
	case "json":
		data, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(data))
	case "graph":
		printGraphOutput(result, pg)
	default:
		for _, name := range result {
			fmt.Println(name)
		}
	}

	return nil
}

func evaluateQuery(expr string, ws *workspace.Workspace, pg *graph.ProjectGraph) ([]string, error) {
	expr = strings.TrimSpace(expr)

	// Handle //... (all projects)
	if expr == "//..." {
		return allProjects(ws), nil
	}

	// Handle deps(project)
	if strings.HasPrefix(expr, "deps(") && strings.HasSuffix(expr, ")") {
		project := strings.TrimPrefix(expr, "deps(")
		project = strings.TrimSuffix(project, ")")
		return getDeps(project, ws, pg)
	}

	// Handle rdeps(project)
	if strings.HasPrefix(expr, "rdeps(") && strings.HasSuffix(expr, ")") {
		project := strings.TrimPrefix(expr, "rdeps(")
		project = strings.TrimSuffix(project, ")")
		return getRdeps(project, ws, pg)
	}

	// Handle kind(type, set)
	if strings.HasPrefix(expr, "kind(") && strings.HasSuffix(expr, ")") {
		inner := strings.TrimPrefix(expr, "kind(")
		inner = strings.TrimSuffix(inner, ")")
		parts := strings.SplitN(inner, ",", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("kind requires two arguments: kind(type, set)")
		}
		kindType := strings.TrimSpace(parts[0])
		setExpr := strings.TrimSpace(parts[1])
		return filterKind(kindType, setExpr, ws, pg)
	}

	// Handle filter(pattern)
	if strings.HasPrefix(expr, "filter(") && strings.HasSuffix(expr, ")") {
		pattern := strings.TrimPrefix(expr, "filter(")
		pattern = strings.TrimSuffix(pattern, ")")
		return filterPattern(pattern, ws)
	}

	// Handle allpaths(a, b)
	if strings.HasPrefix(expr, "allpaths(") && strings.HasSuffix(expr, ")") {
		inner := strings.TrimPrefix(expr, "allpaths(")
		inner = strings.TrimSuffix(inner, ")")
		parts := strings.SplitN(inner, ",", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("allpaths requires two arguments")
		}
		from := strings.TrimSpace(parts[0])
		to := strings.TrimSpace(parts[1])
		return getAllPaths(from, to, ws, pg)
	}

	// Handle somepath(a, b)
	if strings.HasPrefix(expr, "somepath(") && strings.HasSuffix(expr, ")") {
		inner := strings.TrimPrefix(expr, "somepath(")
		inner = strings.TrimSuffix(inner, ")")
		parts := strings.SplitN(inner, ",", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("somepath requires two arguments")
		}
		from := strings.TrimSpace(parts[0])
		to := strings.TrimSpace(parts[1])
		return getSomePath(from, to, ws, pg)
	}

	// Handle set operations: - + ^
	for _, op := range []string{" - ", " + ", " ^ "} {
		if strings.Contains(expr, op) {
			parts := strings.SplitN(expr, op, 2)
			left, err := evaluateQuery(parts[0], ws, pg)
			if err != nil {
				return nil, err
			}
			right, err := evaluateQuery(parts[1], ws, pg)
			if err != nil {
				return nil, err
			}

			switch op {
			case " - ":
				return setDifference(left, right), nil
			case " + ":
				return setUnion(left, right), nil
			case " ^ ":
				return setIntersection(left, right), nil
			}
		}
	}

	// Single project name
	if _, ok := ws.Projects[expr]; ok {
		return []string{expr}, nil
	}

	return nil, fmt.Errorf("unknown query expression: %s", expr)
}

func allProjects(ws *workspace.Workspace) []string {
	result := make([]string, 0, len(ws.Projects))
	for name := range ws.Projects {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

func getDeps(project string, ws *workspace.Workspace, pg *graph.ProjectGraph) ([]string, error) {
	proj, ok := ws.Projects[project]
	if !ok {
		return nil, fmt.Errorf("project not found: %s", project)
	}

	deps := pg.GetDependencies(proj.Name)
	result := make([]string, 0, len(deps))
	for _, d := range deps {
		result = append(result, d)
	}
	sort.Strings(result)
	return result, nil
}

func getRdeps(project string, ws *workspace.Workspace, pg *graph.ProjectGraph) ([]string, error) {
	if _, ok := ws.Projects[project]; !ok {
		return nil, fmt.Errorf("project not found: %s", project)
	}

	deps := pg.GetDependents(project)
	result := make([]string, 0, len(deps))
	for _, d := range deps {
		result = append(result, d)
	}
	sort.Strings(result)
	return result, nil
}

func filterKind(kindType, setExpr string, ws *workspace.Workspace, pg *graph.ProjectGraph) ([]string, error) {
	set, err := evaluateQuery(setExpr, ws, pg)
	if err != nil {
		return nil, err
	}

	result := make([]string, 0)
	for _, name := range set {
		if proj, ok := ws.Projects[name]; ok {
			projType := string(proj.Type)
			if projType == "" {
				projType = "library"
			}
			if strings.HasPrefix(projType, kindType) || kindType == "app" && projType == "application" || kindType == "lib" && projType == "library" {
				result = append(result, name)
			}
		}
	}
	return result, nil
}

func filterPattern(pattern string, ws *workspace.Workspace) ([]string, error) {
	result := make([]string, 0)
	for name := range ws.Projects {
		if strings.Contains(name, pattern) {
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result, nil
}

func getAllPaths(from, to string, ws *workspace.Workspace, pg *graph.ProjectGraph) ([]string, error) {
	if _, ok := ws.Projects[from]; !ok {
		return nil, fmt.Errorf("project not found: %s", from)
	}
	if _, ok := ws.Projects[to]; !ok {
		return nil, fmt.Errorf("project not found: %s", to)
	}

	// BFS to find all projects on paths between from and to
	visited := make(map[string]bool)
	queue := []string{from}
	onPath := make(map[string]bool)

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		if visited[current] {
			continue
		}
		visited[current] = true

		if current == to {
			onPath[current] = true
			continue
		}

		deps := pg.GetDependencies(current)
		for _, dep := range deps {
			queue = append(queue, dep)
		}
	}

	// Trace back
	if !visited[to] {
		return []string{}, nil // No path
	}

	result := make([]string, 0)
	for name := range onPath {
		result = append(result, name)
	}
	sort.Strings(result)
	return result, nil
}

func getSomePath(from, to string, ws *workspace.Workspace, pg *graph.ProjectGraph) ([]string, error) {
	if _, ok := ws.Projects[from]; !ok {
		return nil, fmt.Errorf("project not found: %s", from)
	}
	if _, ok := ws.Projects[to]; !ok {
		return nil, fmt.Errorf("project not found: %s", to)
	}

	// DFS to find one path
	visited := make(map[string]bool)
	path := []string{}

	var dfs func(current string) bool
	dfs = func(current string) bool {
		if visited[current] {
			return false
		}
		visited[current] = true
		path = append(path, current)

		if current == to {
			return true
		}

		deps := pg.GetDependencies(current)
		for _, dep := range deps {
			if dfs(dep) {
				return true
			}
		}

		path = path[:len(path)-1]
		return false
	}

	if dfs(from) {
		return path, nil
	}
	return []string{}, nil
}

func setDifference(a, b []string) []string {
	bSet := make(map[string]bool)
	for _, x := range b {
		bSet[x] = true
	}

	result := make([]string, 0)
	for _, x := range a {
		if !bSet[x] {
			result = append(result, x)
		}
	}
	return result
}

func setUnion(a, b []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0)

	for _, x := range a {
		if !seen[x] {
			seen[x] = true
			result = append(result, x)
		}
	}
	for _, x := range b {
		if !seen[x] {
			seen[x] = true
			result = append(result, x)
		}
	}
	sort.Strings(result)
	return result
}

func setIntersection(a, b []string) []string {
	bSet := make(map[string]bool)
	for _, x := range b {
		bSet[x] = true
	}

	result := make([]string, 0)
	for _, x := range a {
		if bSet[x] {
			result = append(result, x)
		}
	}
	return result
}

func printGraphOutput(projects []string, pg *graph.ProjectGraph) {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	arrowStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	projSet := make(map[string]bool)
	for _, p := range projects {
		projSet[p] = true
	}

	for _, name := range projects {
		fmt.Println(titleStyle.Render(name))
		deps := pg.GetDependencies(name)
		for _, dep := range deps {
			if projSet[dep] {
				fmt.Printf("  %s %s\n", arrowStyle.Render("→"), dep)
			}
		}
	}
}
