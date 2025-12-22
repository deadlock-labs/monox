// Package cli provides the list command for monox.
package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/deadlock-labs/monox/internal/workspace"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/spf13/cobra"
)

var (
	listJSON     bool
	listTasks    bool
	listTags     []string
	listLanguage string
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List projects in the workspace",
	Long: `List all projects discovered in the monox workspace.

Examples:
  monox list
  monox list --json
  monox list --tasks
  monox list --tags=backend
  monox list --language=go`,
	RunE: runList,
}

func init() {
	listCmd.Flags().BoolVar(&listJSON, "json", false, "Output as JSON")
	listCmd.Flags().BoolVar(&listTasks, "tasks", false, "Show available tasks for each project")
	listCmd.Flags().StringSliceVar(&listTags, "tags", nil, "Filter by tags")
	listCmd.Flags().StringVar(&listLanguage, "language", "", "Filter by language")
}

func runList(cmd *cobra.Command, args []string) error {
	ws, err := workspace.Discover(GetWorkspaceRoot())
	if err != nil {
		return fmt.Errorf("failed to discover workspace: %w", err)
	}

	projects := ws.ListProjects()

	if len(listTags) > 0 {
		projects = filterByTags(projects, listTags)
	}

	if listLanguage != "" {
		projects = filterByLanguage(projects, listLanguage)
	}

	sort.Slice(projects, func(i, j int) bool {
		return projects[i].Name < projects[j].Name
	})

	if listJSON {
		return printListJSON(projects)
	}

	return printListText(projects, listTasks)
}

func filterByTags(projects []*api.Project, tags []string) []*api.Project {
	tagSet := make(map[string]bool)
	for _, t := range tags {
		tagSet[t] = true
	}

	var filtered []*api.Project
	for _, p := range projects {
		for _, t := range p.Tags {
			if tagSet[t] {
				filtered = append(filtered, p)
				break
			}
		}
	}
	return filtered
}

func filterByLanguage(projects []*api.Project, language string) []*api.Project {
	var filtered []*api.Project
	for _, p := range projects {
		if strings.EqualFold(p.Language, language) {
			filtered = append(filtered, p)
		}
	}
	return filtered
}

func printListJSON(projects []*api.Project) error {
	type ProjectOutput struct {
		Name     string   `json:"name"`
		Path     string   `json:"path"`
		Language string   `json:"language,omitempty"`
		Tags     []string `json:"tags,omitempty"`
		Tasks    []string `json:"tasks,omitempty"`
	}

	output := make([]ProjectOutput, len(projects))
	for i, p := range projects {
		tasks := make([]string, len(p.Tasks))
		for j, t := range p.Tasks {
			tasks[j] = t.Name
		}

		output[i] = ProjectOutput{
			Name:     p.Name,
			Path:     p.Path,
			Language: p.Language,
			Tags:     p.Tags,
			Tasks:    tasks,
		}
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return err
	}

	fmt.Println(string(data))
	return nil
}

func printListText(projects []*api.Project, showTasks bool) error {
	titleStyle := lipgloss.NewStyle().Bold(true)
	projectStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Bold(true)
	pathStyle := lipgloss.NewStyle().Faint(true)
	langStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	tagStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("13"))
	taskStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("10"))

	fmt.Println(titleStyle.Render("Projects"))
	fmt.Println()

	if len(projects) == 0 {
		fmt.Println("  No projects found")
		return nil
	}

	for _, p := range projects {
		fmt.Printf("  %s\n", projectStyle.Render(p.Name))
		fmt.Printf("    Path: %s\n", pathStyle.Render(p.Path))

		if p.Language != "" {
			fmt.Printf("    Language: %s\n", langStyle.Render(p.Language))
		}

		if len(p.Tags) > 0 {
			tagStrs := make([]string, len(p.Tags))
			for i, t := range p.Tags {
				tagStrs[i] = tagStyle.Render(t)
			}
			fmt.Printf("    Tags: %s\n", strings.Join(tagStrs, ", "))
		}

		if showTasks && len(p.Tasks) > 0 {
			fmt.Printf("    Tasks:\n")
			for _, t := range p.Tasks {
				fmt.Printf("      - %s", taskStyle.Render(t.Name))
				if t.Command != "" {
					fmt.Printf(" %s", pathStyle.Render(fmt.Sprintf("(%s)", t.Command)))
				}
				fmt.Println()
			}
		}

		fmt.Println()
	}

	fmt.Printf("Total: %d project(s)\n", len(projects))

	return nil
}
