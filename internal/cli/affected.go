// Package cli provides the affected command for monox.
package cli

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/graph"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/spf13/cobra"
)

var (
	affectedBase    string
	affectedHead    string
	affectedFiles   bool
	affectedJSON    bool
	affectedPlain   bool
	affectedType    string
	affectedSelect  string
	affectedExclude string
	affectedTarget  string
	affectedAll     bool
)

var affectedCmd = &cobra.Command{
	Use:   "affected",
	Short: "Show projects affected by changes",
	Long: `Show projects that are affected by changes since a base reference.

By default, compares HEAD to the previous commit (HEAD~1).
Use --base and --head to customize the comparison range.

Filtering:
  --type=app|lib|e2e        Filter by project type
  --select=tag1,tag2        Include only projects with these tags
  --exclude=tag1,tag2       Exclude projects with these tags
  --target=name             Show only specific project (with deps if --all)
  --all                     Include all dependencies of matched projects

Examples:
  monox affected
  monox affected --base=main
  monox affected --base=origin/main --head=HEAD
  monox affected --type=app
  monox affected --select=frontend --exclude=e2e
  monox affected --target=api --all`,
	RunE: runAffected,
}

func init() {
	affectedCmd.Flags().StringVar(&affectedBase, "base", "", "Base git reference (default: HEAD~1)")
	affectedCmd.Flags().StringVar(&affectedHead, "head", "", "Head git reference (default: HEAD)")
	affectedCmd.Flags().BoolVar(&affectedFiles, "files", false, "Show changed files")
	affectedCmd.Flags().BoolVar(&affectedJSON, "json", false, "Output as JSON")
	affectedCmd.Flags().BoolVar(&affectedPlain, "plain", false, "Output plain project names only")
	affectedCmd.Flags().StringVar(&affectedType, "type", "", "Filter by project type (app, lib, e2e)")
	affectedCmd.Flags().StringVar(&affectedSelect, "select", "", "Include only projects with these tags (comma-separated)")
	affectedCmd.Flags().StringVar(&affectedExclude, "exclude", "", "Exclude projects with these tags (comma-separated)")
	affectedCmd.Flags().StringVar(&affectedTarget, "target", "", "Show only specific project")
	affectedCmd.Flags().BoolVar(&affectedAll, "all", false, "Include all dependencies of matched projects")
}

func runAffected(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(GetWorkspaceRoot())
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	projectGraph, err := graph.BuildFromWorkspace(ws.Projects)
	if err != nil {
		return fmt.Errorf("failed to build project graph: %w", err)
	}

	if affectedBase == "" {
		affectedBase = graph.GetDefaultBranch(ws.Root)
	}

	detector := graph.NewAffectedDetector(ws.Root, projectGraph)
	affected, err := detector.GetAffectedProjects(affectedBase, affectedHead)
	if err != nil {
		return fmt.Errorf("failed to detect affected projects: %w", err)
	}

	// Apply filters
	affected = filterAffectedProjects(affected, affectedType, affectedSelect, affectedExclude, affectedTarget)

	// If --all flag is set, include dependencies
	if affectedAll && len(affected) > 0 {
		affected = includeAffectedDependencies(affected, projectGraph)
	}

	if affectedPlain {
		for _, p := range affected {
			fmt.Println(p.Name)
		}
		return nil
	}

	if affectedJSON {
		fmt.Println("[")
		for i, p := range affected {
			comma := ","
			if i == len(affected)-1 {
				comma = ""
			}
			fmt.Printf("  %q%s\n", p.Name, comma)
		}
		fmt.Println("]")
		return nil
	}

	titleStyle := lipgloss.NewStyle().Bold(true)
	projectStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	pathStyle := lipgloss.NewStyle().Faint(true)
	tagStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("14"))

	baseRef := affectedBase
	if baseRef == "" {
		baseRef = "HEAD~1"
	}
	headRef := affectedHead
	if headRef == "" {
		headRef = "HEAD"
	}

	fmt.Println(titleStyle.Render(fmt.Sprintf("Affected projects (%s..%s):", baseRef, headRef)))
	fmt.Println()

	if len(affected) == 0 {
		fmt.Println("  No projects affected by changes")
		return nil
	}

	for _, p := range affected {
		line := fmt.Sprintf("  %s", projectStyle.Render(p.Name))
		line += " " + pathStyle.Render(p.Path)

		if len(p.Tags) > 0 {
			line += " "
			for _, tag := range p.Tags {
				line += tagStyle.Render(fmt.Sprintf("[%s]", tag)) + " "
			}
		}

		fmt.Println(line)
	}

	fmt.Println()
	fmt.Printf("Total: %d project(s) affected\n", len(affected))

	return nil
}

// filterAffectedProjects filters projects by type, tags, and target.
func filterAffectedProjects(projects []*api.Project, projectType, selectTags, excludeTags, target string) []*api.Project {
	if projectType == "" && selectTags == "" && excludeTags == "" && target == "" {
		return projects
	}

	var result []*api.Project
	selectTagList := parseTagList(selectTags)
	excludeTagList := parseTagList(excludeTags)

	for _, p := range projects {
		// Filter by target name
		if target != "" && p.Name != target {
			continue
		}

		// Filter by project type
		if projectType != "" {
			pType := getProjectTypeFromProject(p)
			if pType != projectType {
				continue
			}
		}

		// Filter by select tags (must have at least one)
		if len(selectTagList) > 0 {
			if !hasAnyTag(p.Tags, selectTagList) {
				continue
			}
		}

		// Filter by exclude tags (must not have any)
		if len(excludeTagList) > 0 {
			if hasAnyTag(p.Tags, excludeTagList) {
				continue
			}
		}

		result = append(result, p)
	}

	return result
}

// getProjectTypeFromProject determines the project type from tags or conventions.
func getProjectTypeFromProject(p *api.Project) string {
	// Check tags first
	for _, tag := range p.Tags {
		switch tag {
		case "app", "application":
			return "app"
		case "lib", "library":
			return "lib"
		case "e2e", "e2e-test":
			return "e2e"
		}
	}

	// Check by project name conventions
	name := strings.ToLower(p.Name)
	if strings.HasSuffix(name, "-e2e") || strings.Contains(name, "-e2e-") {
		return "e2e"
	}
	if strings.HasSuffix(name, "-lib") || strings.HasPrefix(name, "lib-") {
		return "lib"
	}
	if strings.HasSuffix(name, "-app") || strings.HasPrefix(name, "app-") {
		return "app"
	}

	// Check if it has typical app characteristics
	for _, task := range p.Tasks {
		if task.Name == "serve" || task.Name == "start" {
			return "app"
		}
	}

	// Default to lib
	return "lib"
}

// parseTagList parses a comma-separated tag list.
func parseTagList(tags string) []string {
	if tags == "" {
		return nil
	}
	result := strings.Split(tags, ",")
	for i := range result {
		result[i] = strings.TrimSpace(result[i])
	}
	return result
}

// hasAnyTag checks if the project has any of the specified tags.
func hasAnyTag(projectTags, checkTags []string) bool {
	tagSet := make(map[string]bool)
	for _, t := range projectTags {
		tagSet[t] = true
	}
	for _, t := range checkTags {
		if tagSet[t] {
			return true
		}
	}
	return false
}

// includeAffectedDependencies expands the project list to include all dependencies.
func includeAffectedDependencies(projects []*api.Project, pg *graph.ProjectGraph) []*api.Project {
	seen := make(map[string]*api.Project)

	var collectDeps func(name string)
	collectDeps = func(name string) {
		if _, ok := seen[name]; ok {
			return
		}

		if p, exists := pg.GetProject(name); exists {
			seen[name] = p
			for _, dep := range pg.GetDependencies(name) {
				collectDeps(dep)
			}
		}
	}

	// Start with the matched projects and collect all their dependencies
	for _, p := range projects {
		collectDeps(p.Name)
	}

	result := make([]*api.Project, 0, len(seen))
	for _, p := range seen {
		result = append(result, p)
	}

	return result
}
