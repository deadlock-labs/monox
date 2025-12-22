// Package sandbox provides hermetic build isolation for monox.
package sandbox

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/deadlock-labs/monox/pkg/api"
)

// Mode represents the sandbox isolation mode.
type Mode string

const (
	ModeNone        Mode = "none"
	ModeLocal       Mode = "local"
	ModeDocker      Mode = "docker"
	ModeFirecracker Mode = "firecracker"
)

// Config holds sandbox configuration.
type Config struct {
	Mode           Mode     `json:"mode" yaml:"mode"`
	ReadOnlyPaths  []string `json:"readOnlyPaths" yaml:"readOnlyPaths"`
	WritablePaths  []string `json:"writablePaths" yaml:"writablePaths"`
	NetworkEnabled bool     `json:"networkEnabled" yaml:"networkEnabled"`
	TmpfsSize      string   `json:"tmpfsSize" yaml:"tmpfsSize"`
	Timeout        int      `json:"timeout" yaml:"timeout"`
	DockerImage    string   `json:"dockerImage" yaml:"dockerImage"`
	EnvVars        []string `json:"envVars" yaml:"envVars"`
}

// DefaultConfig returns the default sandbox configuration.
func DefaultConfig() *Config {
	return &Config{
		Mode:           ModeNone,
		NetworkEnabled: true,
		TmpfsSize:      "512M",
		Timeout:        3600,
	}
}

// Sandbox provides hermetic build execution.
type Sandbox struct {
	config    *Config
	workspace string
}

// New creates a new sandbox.
func New(config *Config, workspace string) *Sandbox {
	if config == nil {
		config = DefaultConfig()
	}
	return &Sandbox{
		config:    config,
		workspace: workspace,
	}
}

// Execute runs a command in the sandbox.
func (s *Sandbox) Execute(ctx context.Context, task *api.TargetConfig, workDir string) (*ExecutionResult, error) {
	switch s.config.Mode {
	case ModeNone:
		return s.executeNative(ctx, task, workDir)
	case ModeLocal:
		return s.executeLocal(ctx, task, workDir)
	case ModeDocker:
		return s.executeDocker(ctx, task, workDir)
	case ModeFirecracker:
		return s.executeFirecracker(ctx, task, workDir)
	default:
		return s.executeNative(ctx, task, workDir)
	}
}

// ExecutionResult holds the result of sandboxed execution.
type ExecutionResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
	Duration int64
}

func (s *Sandbox) executeNative(ctx context.Context, task *api.TargetConfig, workDir string) (*ExecutionResult, error) {
	command := task.Command
	if command == "" && len(task.Commands) > 0 {
		command = strings.Join(task.Commands, " && ")
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = workDir
	cmd.Env = os.Environ()

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return nil, err
		}
	}

	return &ExecutionResult{
		ExitCode: exitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}

func (s *Sandbox) executeLocal(ctx context.Context, task *api.TargetConfig, workDir string) (*ExecutionResult, error) {
	if runtime.GOOS != "linux" {
		return s.executeNative(ctx, task, workDir)
	}

	command := task.Command
	if command == "" && len(task.Commands) > 0 {
		command = strings.Join(task.Commands, " && ")
	}

	args := []string{}
	args = append(args, "--mount", "--uts", "--ipc", "--pid", "--fork")

	if !s.config.NetworkEnabled {
		args = append(args, "--net")
	}

	args = append(args, "--", "sh", "-c", command)

	cmd := exec.CommandContext(ctx, "unshare", args...)
	cmd.Dir = workDir
	cmd.Env = filterEnv(s.config.EnvVars)

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return nil, err
		}
	}

	return &ExecutionResult{
		ExitCode: exitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}

func (s *Sandbox) executeDocker(ctx context.Context, task *api.TargetConfig, workDir string) (*ExecutionResult, error) {
	command := task.Command
	if command == "" && len(task.Commands) > 0 {
		command = strings.Join(task.Commands, " && ")
	}

	image := s.config.DockerImage
	if image == "" {
		image = "alpine:latest"
	}

	args := []string{
		"run",
		"--rm",
		"-v", fmt.Sprintf("%s:%s", s.workspace, "/workspace"),
		"-w", filepath.Join("/workspace", strings.TrimPrefix(workDir, s.workspace)),
	}

	for _, path := range s.config.ReadOnlyPaths {
		args = append(args, "-v", fmt.Sprintf("%s:%s:ro", path, path))
	}

	for _, path := range s.config.WritablePaths {
		args = append(args, "-v", fmt.Sprintf("%s:%s", path, path))
	}

	if !s.config.NetworkEnabled {
		args = append(args, "--network", "none")
	}

	for _, env := range s.config.EnvVars {
		args = append(args, "-e", env)
	}

	if s.config.TmpfsSize != "" {
		args = append(args, "--tmpfs", fmt.Sprintf("/tmp:size=%s", s.config.TmpfsSize))
	}

	args = append(args, image, "sh", "-c", command)

	cmd := exec.CommandContext(ctx, "docker", args...)

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return nil, err
		}
	}

	return &ExecutionResult{
		ExitCode: exitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}

func (s *Sandbox) executeFirecracker(ctx context.Context, task *api.TargetConfig, workDir string) (*ExecutionResult, error) {
	return nil, fmt.Errorf("firecracker mode not yet implemented")
}

func filterEnv(allowList []string) []string {
	if len(allowList) == 0 {
		allowList = []string{"PATH", "HOME", "USER", "LANG", "LC_ALL"}
	}

	allowSet := make(map[string]bool)
	for _, name := range allowList {
		allowSet[name] = true
	}

	var result []string
	for _, env := range os.Environ() {
		parts := strings.SplitN(env, "=", 2)
		if len(parts) == 2 && allowSet[parts[0]] {
			result = append(result, env)
		}
	}

	return result
}

// InputCollector collects inputs for hermetic builds.
type InputCollector struct {
	workspace string
	inputs    map[string]FileInput
}

// FileInput represents an input file for hermetic builds.
type FileInput struct {
	Path         string
	Hash         string
	Size         int64
	IsExecutable bool
}

// NewInputCollector creates a new input collector.
func NewInputCollector(workspace string) *InputCollector {
	return &InputCollector{
		workspace: workspace,
		inputs:    make(map[string]FileInput),
	}
}

// Collect collects all inputs from the given paths.
func (c *InputCollector) Collect(paths []string) error {
	for _, path := range paths {
		fullPath := filepath.Join(c.workspace, path)
		err := filepath.Walk(fullPath, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}

			relPath, _ := filepath.Rel(c.workspace, p)
			c.inputs[relPath] = FileInput{
				Path:         relPath,
				Size:         info.Size(),
				IsExecutable: info.Mode()&0111 != 0,
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// CopyToSandbox copies collected inputs to the sandbox directory.
func (c *InputCollector) CopyToSandbox(sandboxDir string) error {
	for path := range c.inputs {
		src := filepath.Join(c.workspace, path)
		dst := filepath.Join(sandboxDir, path)

		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}

		if err := copyFile(src, dst); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	if err != nil {
		return err
	}

	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	return os.Chmod(dst, info.Mode())
}

// OutputCollector collects outputs from hermetic builds.
type OutputCollector struct {
	sandboxDir string
	workspace  string
	outputs    []string
}

// NewOutputCollector creates a new output collector.
func NewOutputCollector(sandboxDir, workspace string) *OutputCollector {
	return &OutputCollector{
		sandboxDir: sandboxDir,
		workspace:  workspace,
	}
}

// Collect collects outputs from the sandbox.
func (c *OutputCollector) Collect(outputPaths []string) error {
	for _, path := range outputPaths {
		sandboxPath := filepath.Join(c.sandboxDir, path)
		info, err := os.Stat(sandboxPath)
		if err != nil {
			continue
		}

		if info.IsDir() {
			err = filepath.Walk(sandboxPath, func(p string, info os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				if !info.IsDir() {
					rel, _ := filepath.Rel(c.sandboxDir, p)
					c.outputs = append(c.outputs, rel)
				}
				return nil
			})
			if err != nil {
				return err
			}
		} else {
			c.outputs = append(c.outputs, path)
		}
	}
	return nil
}

// CopyToWorkspace copies outputs back to the workspace.
func (c *OutputCollector) CopyToWorkspace() error {
	for _, path := range c.outputs {
		src := filepath.Join(c.sandboxDir, path)
		dst := filepath.Join(c.workspace, path)

		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}

		if err := copyFile(src, dst); err != nil {
			return err
		}
	}
	return nil
}
