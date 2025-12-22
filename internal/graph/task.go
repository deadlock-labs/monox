// Package graph provides task graph construction and scheduling for monox.
package graph

import (
	"fmt"
	"sort"
	"sync"

	"github.com/deadlock-labs/monox/pkg/api"
)

// TaskID uniquely identifies a task.
type TaskID struct {
	Project string
	Task    string
}

func (t TaskID) String() string {
	return fmt.Sprintf("%s:%s", t.Project, t.Task)
}

// TaskNode represents a task in the task graph.
type TaskNode struct {
	ID           TaskID
	Project      *api.Project
	Task         api.Task
	Dependencies []TaskID
	Status       TaskStatus
	Hash         string
	Cached       bool
}

// TaskStatus represents the execution status of a task.
type TaskStatus int

const (
	TaskPending TaskStatus = iota
	TaskRunning
	TaskCompleted
	TaskFailed
	TaskSkipped
	TaskCached
)

func (s TaskStatus) String() string {
	switch s {
	case TaskPending:
		return "pending"
	case TaskRunning:
		return "running"
	case TaskCompleted:
		return "completed"
	case TaskFailed:
		return "failed"
	case TaskSkipped:
		return "skipped"
	case TaskCached:
		return "cached"
	default:
		return "unknown"
	}
}

// TaskGraph represents the execution graph of tasks.
type TaskGraph struct {
	mu       sync.RWMutex
	nodes    map[string]*TaskNode // TaskID.String() -> TaskNode
	edges    map[string][]string  // TaskID -> dependencies
	reverse  map[string][]string  // TaskID -> dependents
	projects *ProjectGraph
}

// NewTaskGraph creates a new task graph.
func NewTaskGraph(projectGraph *ProjectGraph) *TaskGraph {
	return &TaskGraph{
		nodes:    make(map[string]*TaskNode),
		edges:    make(map[string][]string),
		reverse:  make(map[string][]string),
		projects: projectGraph,
	}
}

// AddTask adds a task to the graph.
func (g *TaskGraph) AddTask(project *api.Project, task api.Task) TaskID {
	g.mu.Lock()
	defer g.mu.Unlock()

	id := TaskID{Project: project.Name, Task: task.Name}
	key := id.String()

	g.nodes[key] = &TaskNode{
		ID:      id,
		Project: project,
		Task:    task,
		Status:  TaskPending,
	}

	if _, ok := g.edges[key]; !ok {
		g.edges[key] = []string{}
	}
	if _, ok := g.reverse[key]; !ok {
		g.reverse[key] = []string{}
	}

	return id
}

// AddDependency adds a dependency between tasks.
func (g *TaskGraph) AddDependency(from, to TaskID) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	fromKey := from.String()
	toKey := to.String()

	if _, ok := g.nodes[fromKey]; !ok {
		return fmt.Errorf("task %s not found", fromKey)
	}
	if _, ok := g.nodes[toKey]; !ok {
		return fmt.Errorf("task %s not found", toKey)
	}

	g.edges[fromKey] = append(g.edges[fromKey], toKey)
	g.reverse[toKey] = append(g.reverse[toKey], fromKey)
	g.nodes[fromKey].Dependencies = append(g.nodes[fromKey].Dependencies, to)

	return nil
}

// GetTask returns a task node by ID.
func (g *TaskGraph) GetTask(id TaskID) (*TaskNode, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	node, ok := g.nodes[id.String()]
	return node, ok
}

// GetReadyTasks returns tasks that are ready to execute.
func (g *TaskGraph) GetReadyTasks() []*TaskNode {
	g.mu.RLock()
	defer g.mu.RUnlock()

	var ready []*TaskNode

	for key, node := range g.nodes {
		if node.Status != TaskPending {
			continue
		}

		allDepsComplete := true
		for _, depKey := range g.edges[key] {
			depNode := g.nodes[depKey]
			if depNode.Status != TaskCompleted && depNode.Status != TaskCached && depNode.Status != TaskSkipped {
				allDepsComplete = false
				break
			}
		}

		if allDepsComplete {
			ready = append(ready, node)
		}
	}

	sort.Slice(ready, func(i, j int) bool {
		return ready[i].ID.String() < ready[j].ID.String()
	})

	return ready
}

// SetStatus updates the status of a task.
func (g *TaskGraph) SetStatus(id TaskID, status TaskStatus) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if node, ok := g.nodes[id.String()]; ok {
		node.Status = status
	}
}

// SetHash updates the hash of a task.
func (g *TaskGraph) SetHash(id TaskID, hash string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if node, ok := g.nodes[id.String()]; ok {
		node.Hash = hash
	}
}

// SetCached marks a task as cached.
func (g *TaskGraph) SetCached(id TaskID, cached bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if node, ok := g.nodes[id.String()]; ok {
		node.Cached = cached
	}
}

// AllComplete returns true if all tasks are complete.
func (g *TaskGraph) AllComplete() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()

	for _, node := range g.nodes {
		if node.Status == TaskPending || node.Status == TaskRunning {
			return false
		}
	}
	return true
}

// HasFailures returns true if any task failed.
func (g *TaskGraph) HasFailures() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()

	for _, node := range g.nodes {
		if node.Status == TaskFailed {
			return true
		}
	}
	return false
}

// GetStats returns execution statistics.
func (g *TaskGraph) GetStats() TaskStats {
	g.mu.RLock()
	defer g.mu.RUnlock()

	stats := TaskStats{}
	for _, node := range g.nodes {
		stats.Total++
		switch node.Status {
		case TaskCompleted:
			stats.Completed++
		case TaskFailed:
			stats.Failed++
		case TaskSkipped:
			stats.Skipped++
		case TaskCached:
			stats.Cached++
		case TaskRunning:
			stats.Running++
		case TaskPending:
			stats.Pending++
		}
	}
	return stats
}

// TaskStats holds task execution statistics.
type TaskStats struct {
	Total     int
	Pending   int
	Running   int
	Completed int
	Failed    int
	Skipped   int
	Cached    int
}

// TopologicalSort returns tasks in dependency order.
func (g *TaskGraph) TopologicalSort() ([]TaskID, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	inDegree := make(map[string]int)
	for key := range g.nodes {
		inDegree[key] = len(g.edges[key])
	}

	var queue []string
	for key, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, key)
		}
	}

	sort.Strings(queue)

	var result []TaskID
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]

		node := g.nodes[key]
		result = append(result, node.ID)

		var nextNodes []string
		for _, depKey := range g.reverse[key] {
			inDegree[depKey]--
			if inDegree[depKey] == 0 {
				nextNodes = append(nextNodes, depKey)
			}
		}
		sort.Strings(nextNodes)
		queue = append(queue, nextNodes...)
	}

	if len(result) != len(g.nodes) {
		return nil, fmt.Errorf("cycle detected in task dependencies")
	}

	return result, nil
}

// BuildTaskGraph constructs a task graph for running tasks on projects.
func BuildTaskGraph(projectGraph *ProjectGraph, taskNames []string, projects []*api.Project, taskConfig map[string]api.TaskPipelineConfig) (*TaskGraph, error) {
	taskGraph := NewTaskGraph(projectGraph)

	for _, project := range projects {
		for _, taskName := range taskNames {
			var task api.Task
			found := false
			for _, t := range project.Tasks {
				if t.Name == taskName {
					task = t
					found = true
					break
				}
			}
			if !found {
				continue
			}

			taskGraph.AddTask(project, task)
		}
	}

	for _, project := range projects {
		for _, taskName := range taskNames {
			taskID := TaskID{Project: project.Name, Task: taskName}
			if _, ok := taskGraph.GetTask(taskID); !ok {
				continue
			}

			if config, ok := taskConfig[taskName]; ok {
				for _, depTaskName := range config.DependsOn {
					cleanDepName := depTaskName
					isSelfDep := false

					if len(depTaskName) > 0 && depTaskName[0] == '^' {
						cleanDepName = depTaskName[1:]
						isSelfDep = false
					} else {
						isSelfDep = true
					}

					if isSelfDep {
						depID := TaskID{Project: project.Name, Task: cleanDepName}
						if _, ok := taskGraph.GetTask(depID); ok {
							_ = taskGraph.AddDependency(taskID, depID)
						}
					} else {
						for _, depProject := range projectGraph.GetDependencies(project.Name) {
							depID := TaskID{Project: depProject, Task: cleanDepName}
							if _, ok := taskGraph.GetTask(depID); ok {
								_ = taskGraph.AddDependency(taskID, depID)
							}
						}
					}
				}
			}

			for _, dep := range projectGraph.GetDependencies(project.Name) {
				for _, tn := range taskNames {
					depID := TaskID{Project: dep, Task: tn}
					if _, ok := taskGraph.GetTask(depID); ok {
						_ = taskGraph.AddDependency(taskID, depID)
					}
				}
			}
		}
	}

	return taskGraph, nil
}

// Nodes returns all task nodes.
func (g *TaskGraph) Nodes() []*TaskNode {
	g.mu.RLock()
	defer g.mu.RUnlock()

	nodes := make([]*TaskNode, 0, len(g.nodes))
	for _, n := range g.nodes {
		nodes = append(nodes, n)
	}
	return nodes
}

// Size returns the number of tasks.
func (g *TaskGraph) Size() int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.nodes)
}
