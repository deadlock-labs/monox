// Package graph provides dependency graph construction and analysis for monox.
package graph

import (
	"fmt"
	"sort"

	"github.com/deadlock-labs/monox/pkg/api"
)

// ProjectGraph represents the dependency graph between projects.
type ProjectGraph struct {
	projects map[string]*api.Project
	edges    map[string][]string // project -> dependencies
	reverse  map[string][]string // project -> dependents
}

// NewProjectGraph creates a new project dependency graph.
func NewProjectGraph() *ProjectGraph {
	return &ProjectGraph{
		projects: make(map[string]*api.Project),
		edges:    make(map[string][]string),
		reverse:  make(map[string][]string),
	}
}

// AddProject adds a project to the graph.
func (g *ProjectGraph) AddProject(project *api.Project) {
	g.projects[project.Name] = project
	if _, ok := g.edges[project.Name]; !ok {
		g.edges[project.Name] = []string{}
	}
	if _, ok := g.reverse[project.Name]; !ok {
		g.reverse[project.Name] = []string{}
	}
}

// AddDependency adds a dependency edge between projects.
func (g *ProjectGraph) AddDependency(from, to string) error {
	if _, ok := g.projects[from]; !ok {
		return fmt.Errorf("project %q not found", from)
	}
	if _, ok := g.projects[to]; !ok {
		return fmt.Errorf("project %q not found", to)
	}

	g.edges[from] = append(g.edges[from], to)
	g.reverse[to] = append(g.reverse[to], from)
	return nil
}

// GetProject returns a project by name.
func (g *ProjectGraph) GetProject(name string) (*api.Project, bool) {
	p, ok := g.projects[name]
	return p, ok
}

// GetDependencies returns the dependencies of a project.
func (g *ProjectGraph) GetDependencies(name string) []string {
	return g.edges[name]
}

// GetDependents returns the projects that depend on the given project.
func (g *ProjectGraph) GetDependents(name string) []string {
	return g.reverse[name]
}

// GetAllDependencies returns all transitive dependencies of a project.
func (g *ProjectGraph) GetAllDependencies(name string) []string {
	visited := make(map[string]bool)
	var result []string

	var dfs func(n string)
	dfs = func(n string) {
		for _, dep := range g.edges[n] {
			if !visited[dep] {
				visited[dep] = true
				result = append(result, dep)
				dfs(dep)
			}
		}
	}

	dfs(name)
	return result
}

// GetAllDependents returns all transitive dependents of a project.
func (g *ProjectGraph) GetAllDependents(name string) []string {
	visited := make(map[string]bool)
	var result []string

	var dfs func(n string)
	dfs = func(n string) {
		for _, dep := range g.reverse[n] {
			if !visited[dep] {
				visited[dep] = true
				result = append(result, dep)
				dfs(dep)
			}
		}
	}

	dfs(name)
	return result
}

// TopologicalSort returns projects in dependency order (dependencies first).
func (g *ProjectGraph) TopologicalSort() ([]string, error) {
	inDegree := make(map[string]int)
	for name := range g.projects {
		inDegree[name] = 0
	}

	for _, deps := range g.edges {
		for _, dep := range deps {
			inDegree[dep]++
		}
	}

	var queue []string
	for name, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, name)
		}
	}

	sort.Strings(queue)

	var result []string
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		result = append(result, node)

		var nextNodes []string
		for _, dep := range g.edges[node] {
			inDegree[dep]--
			if inDegree[dep] == 0 {
				nextNodes = append(nextNodes, dep)
			}
		}
		sort.Strings(nextNodes)
		queue = append(queue, nextNodes...)
	}

	if len(result) != len(g.projects) {
		return nil, fmt.Errorf("cycle detected in project dependencies")
	}

	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}

	return result, nil
}

// DetectCycles returns any cycles found in the graph.
func (g *ProjectGraph) DetectCycles() [][]string {
	var cycles [][]string
	visited := make(map[string]int) // 0: unvisited, 1: visiting, 2: visited
	path := []string{}

	var dfs func(node string) bool
	dfs = func(node string) bool {
		visited[node] = 1
		path = append(path, node)

		for _, dep := range g.edges[node] {
			if visited[dep] == 1 {
				cycleStart := -1
				for i, n := range path {
					if n == dep {
						cycleStart = i
						break
					}
				}
				if cycleStart >= 0 {
					cycle := make([]string, len(path)-cycleStart)
					copy(cycle, path[cycleStart:])
					cycles = append(cycles, cycle)
				}
				return true
			}
			if visited[dep] == 0 {
				if dfs(dep) {
					return true
				}
			}
		}

		path = path[:len(path)-1]
		visited[node] = 2
		return false
	}

	for name := range g.projects {
		if visited[name] == 0 {
			dfs(name)
		}
	}

	return cycles
}

// Projects returns all projects in the graph.
func (g *ProjectGraph) Projects() []*api.Project {
	projects := make([]*api.Project, 0, len(g.projects))
	for _, p := range g.projects {
		projects = append(projects, p)
	}
	return projects
}

// Size returns the number of projects in the graph.
func (g *ProjectGraph) Size() int {
	return len(g.projects)
}

// BuildFromWorkspace constructs a project graph from workspace projects.
func BuildFromWorkspace(projects map[string]*api.Project) (*ProjectGraph, error) {
	graph := NewProjectGraph()

	for _, project := range projects {
		graph.AddProject(project)
	}

	for _, project := range projects {
		for _, dep := range project.Dependencies {
			if dep.Type == "internal" {
				if _, ok := projects[dep.Name]; ok {
					if err := graph.AddDependency(project.Name, dep.Name); err != nil {
						return nil, err
					}
				}
			}
		}
	}

	return graph, nil
}

// Filter returns a new graph containing only the specified projects.
func (g *ProjectGraph) Filter(names []string) *ProjectGraph {
	nameSet := make(map[string]bool)
	for _, n := range names {
		nameSet[n] = true
	}

	filtered := NewProjectGraph()

	for name, project := range g.projects {
		if nameSet[name] {
			filtered.AddProject(project)
		}
	}

	for from, deps := range g.edges {
		if !nameSet[from] {
			continue
		}
		for _, to := range deps {
			if nameSet[to] {
				_ = filtered.AddDependency(from, to)
			}
		}
	}

	return filtered
}

// Subgraph returns a subgraph containing the project and all its dependencies.
func (g *ProjectGraph) Subgraph(name string, includeDependents bool) *ProjectGraph {
	names := []string{name}
	names = append(names, g.GetAllDependencies(name)...)

	if includeDependents {
		names = append(names, g.GetAllDependents(name)...)
	}

	return g.Filter(names)
}
