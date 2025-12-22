// Package graph provides affected project detection for monox.
package graph

import (
	"bufio"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/rs/zerolog/log"
)

// AffectedDetector detects projects affected by changes.
type AffectedDetector struct {
	workspaceRoot string
	projectGraph  *ProjectGraph
}

// NewAffectedDetector creates a new affected detector.
func NewAffectedDetector(workspaceRoot string, projectGraph *ProjectGraph) *AffectedDetector {
	return &AffectedDetector{
		workspaceRoot: workspaceRoot,
		projectGraph:  projectGraph,
	}
}

// GetAffectedProjects returns projects affected by changes since the base ref.
func (d *AffectedDetector) GetAffectedProjects(base string, head string) ([]*api.Project, error) {
	if base == "" {
		base = "HEAD~1"
	}
	if head == "" {
		head = "HEAD"
	}

	changedFiles, err := d.getChangedFiles(base, head)
	if err != nil {
		return nil, err
	}

	log.Debug().Strs("files", changedFiles).Msg("Changed files")

	affectedProjects := d.findAffectedProjects(changedFiles)

	withDependents := d.includeAffectedDependents(affectedProjects)

	return withDependents, nil
}

// GetChangedFilesSinceBranch returns files changed since branching from base.
func (d *AffectedDetector) GetChangedFilesSinceBranch(base string) ([]string, error) {
	mergeBase, err := d.getMergeBase(base, "HEAD")
	if err != nil {
		return nil, err
	}

	return d.getChangedFiles(mergeBase, "HEAD")
}

// getChangedFiles returns files changed between two refs.
func (d *AffectedDetector) getChangedFiles(base, head string) ([]string, error) {
	cmd := exec.Command("git", "diff", "--name-only", base, head)
	cmd.Dir = d.workspaceRoot

	output, err := cmd.Output()
	if err != nil {
		cmd = exec.Command("git", "diff", "--name-only", base+".."+head)
		cmd.Dir = d.workspaceRoot
		output, err = cmd.Output()
		if err != nil {
			return nil, err
		}
	}

	var files []string
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		file := strings.TrimSpace(scanner.Text())
		if file != "" {
			files = append(files, file)
		}
	}

	untracked, _ := d.getUntrackedFiles()
	files = append(files, untracked...)

	staged, _ := d.getStagedFiles()
	files = append(files, staged...)

	return uniqueStrings(files), scanner.Err()
}

// getUntrackedFiles returns untracked files.
func (d *AffectedDetector) getUntrackedFiles() ([]string, error) {
	cmd := exec.Command("git", "ls-files", "--others", "--exclude-standard")
	cmd.Dir = d.workspaceRoot

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var files []string
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		file := strings.TrimSpace(scanner.Text())
		if file != "" {
			files = append(files, file)
		}
	}

	return files, scanner.Err()
}

// getStagedFiles returns staged files.
func (d *AffectedDetector) getStagedFiles() ([]string, error) {
	cmd := exec.Command("git", "diff", "--name-only", "--cached")
	cmd.Dir = d.workspaceRoot

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var files []string
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		file := strings.TrimSpace(scanner.Text())
		if file != "" {
			files = append(files, file)
		}
	}

	return files, scanner.Err()
}

// getMergeBase returns the merge base of two refs.
func (d *AffectedDetector) getMergeBase(ref1, ref2 string) (string, error) {
	cmd := exec.Command("git", "merge-base", ref1, ref2)
	cmd.Dir = d.workspaceRoot

	output, err := cmd.Output()
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(output)), nil
}

// findAffectedProjects finds projects affected by the changed files.
func (d *AffectedDetector) findAffectedProjects(changedFiles []string) []*api.Project {
	affected := make(map[string]*api.Project)

	for _, project := range d.projectGraph.Projects() {
		for _, file := range changedFiles {
			if d.fileAffectsProject(file, project) {
				affected[project.Name] = project
				break
			}
		}
	}

	projects := make([]*api.Project, 0, len(affected))
	for _, p := range affected {
		projects = append(projects, p)
	}

	return projects
}

// fileAffectsProject checks if a file affects a project.
func (d *AffectedDetector) fileAffectsProject(file string, project *api.Project) bool {
	projectPath := project.Path
	if projectPath == "." {
		return true
	}

	if strings.HasPrefix(file, projectPath+"/") || file == projectPath {
		return true
	}

	if strings.HasPrefix(file, filepath.Join(projectPath, "")) {
		return true
	}

	return false
}

// includeAffectedDependents adds projects that depend on affected projects.
func (d *AffectedDetector) includeAffectedDependents(affected []*api.Project) []*api.Project {
	result := make(map[string]*api.Project)

	for _, p := range affected {
		result[p.Name] = p
	}

	for _, p := range affected {
		dependents := d.projectGraph.GetAllDependents(p.Name)
		for _, depName := range dependents {
			if dep, ok := d.projectGraph.GetProject(depName); ok {
				result[depName] = dep
			}
		}
	}

	projects := make([]*api.Project, 0, len(result))
	for _, p := range result {
		projects = append(projects, p)
	}

	return projects
}

// GetAffectedByFiles returns projects affected by specific files.
func (d *AffectedDetector) GetAffectedByFiles(files []string) []*api.Project {
	affected := d.findAffectedProjects(files)
	return d.includeAffectedDependents(affected)
}

// IsProjectAffected checks if a specific project is affected.
func (d *AffectedDetector) IsProjectAffected(projectName string, base string, head string) (bool, error) {
	affected, err := d.GetAffectedProjects(base, head)
	if err != nil {
		return false, err
	}

	for _, p := range affected {
		if p.Name == projectName {
			return true, nil
		}
	}

	return false, nil
}

// GetAffectedGraph returns a project graph of only affected projects.
func (d *AffectedDetector) GetAffectedGraph(base string, head string) (*ProjectGraph, error) {
	affected, err := d.GetAffectedProjects(base, head)
	if err != nil {
		return nil, err
	}

	names := make([]string, len(affected))
	for i, p := range affected {
		names[i] = p.Name
	}

	return d.projectGraph.Filter(names), nil
}

func uniqueStrings(input []string) []string {
	seen := make(map[string]bool)
	var result []string

	for _, s := range input {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}

	return result
}

// GetCurrentBranch returns the current git branch.
func GetCurrentBranch(workspaceRoot string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = workspaceRoot

	output, err := cmd.Output()
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(output)), nil
}

// GetDefaultBranch returns the default branch (main or master).
func GetDefaultBranch(workspaceRoot string) string {
	cmd := exec.Command("git", "rev-parse", "--verify", "main")
	cmd.Dir = workspaceRoot
	if err := cmd.Run(); err == nil {
		return "main"
	}

	cmd = exec.Command("git", "rev-parse", "--verify", "master")
	cmd.Dir = workspaceRoot
	if err := cmd.Run(); err == nil {
		return "master"
	}

	return "main"
}
