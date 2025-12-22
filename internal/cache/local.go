// Package cache provides caching infrastructure for monox.
package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/rs/zerolog/log"
	"github.com/zeebo/xxh3"
)

// Cache is the interface for cache implementations.
type Cache interface {
	Get(ctx context.Context, hash string) (*api.CacheEntry, error)
	Put(ctx context.Context, entry *api.CacheEntry, outputs []string) error
	Has(ctx context.Context, hash string) (bool, error)
	Delete(ctx context.Context, hash string) error
	RestoreOutputs(ctx context.Context, hash string, projectPath string) error
	Close() error
}

// LocalCache implements filesystem-based caching.
type LocalCache struct {
	cacheDir      string
	workspaceRoot string
}

// NewLocalCache creates a new local filesystem cache.
func NewLocalCache(cacheDir, workspaceRoot string) (*LocalCache, error) {
	absDir := cacheDir
	if !filepath.IsAbs(cacheDir) {
		absDir = filepath.Join(workspaceRoot, cacheDir)
	}

	dirs := []string{
		filepath.Join(absDir, "outputs"),
		filepath.Join(absDir, "meta"),
		filepath.Join(absDir, "logs"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create cache directory: %w", err)
		}
	}

	return &LocalCache{
		cacheDir:      absDir,
		workspaceRoot: workspaceRoot,
	}, nil
}

// Get retrieves a cache entry.
func (c *LocalCache) Get(ctx context.Context, hash string) (*api.CacheEntry, error) {
	metaPath := c.metaPath(hash)
	data, err := os.ReadFile(metaPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var entry api.CacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, err
	}

	return &entry, nil
}

// Put stores a cache entry with outputs.
func (c *LocalCache) Put(ctx context.Context, entry *api.CacheEntry, outputs []string) error {
	metaPath := c.metaPath(entry.Hash)
	metaData, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(metaPath, metaData, 0644); err != nil {
		return err
	}

	if entry.Stdout != "" {
		logPath := filepath.Join(c.cacheDir, "logs", entry.Hash+".stdout")
		if err := os.WriteFile(logPath, []byte(entry.Stdout), 0644); err != nil {
			return err
		}
	}
	if entry.Stderr != "" {
		logPath := filepath.Join(c.cacheDir, "logs", entry.Hash+".stderr")
		if err := os.WriteFile(logPath, []byte(entry.Stderr), 0644); err != nil {
			return err
		}
	}

	if len(outputs) > 0 {
		outputDir := c.outputPath(entry.Hash)
		if err := os.MkdirAll(outputDir, 0755); err != nil {
			return err
		}

		for _, output := range outputs {
			srcPath := filepath.Join(c.workspaceRoot, output)
			info, err := os.Stat(srcPath)
			if err != nil {
				continue
			}

			relPath := output
			dstPath := filepath.Join(outputDir, relPath)

			if info.IsDir() {
				if err := copyDir(srcPath, dstPath); err != nil {
					log.Warn().Err(err).Str("path", output).Msg("Failed to cache directory")
				}
			} else {
				if err := copyFile(srcPath, dstPath); err != nil {
					log.Warn().Err(err).Str("path", output).Msg("Failed to cache file")
				}
			}
		}
	}

	return nil
}

// Has checks if a cache entry exists.
func (c *LocalCache) Has(ctx context.Context, hash string) (bool, error) {
	metaPath := c.metaPath(hash)
	_, err := os.Stat(metaPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Delete removes a cache entry.
func (c *LocalCache) Delete(ctx context.Context, hash string) error {
	if err := os.Remove(c.metaPath(hash)); err != nil && !os.IsNotExist(err) {
		return err
	}

	outputDir := c.outputPath(hash)
	if err := os.RemoveAll(outputDir); err != nil && !os.IsNotExist(err) {
		return err
	}

	for _, ext := range []string{".stdout", ".stderr"} {
		logPath := filepath.Join(c.cacheDir, "logs", hash+ext)
		os.Remove(logPath)
	}

	return nil
}

// RestoreOutputs restores cached outputs to the project directory.
func (c *LocalCache) RestoreOutputs(ctx context.Context, hash string, projectPath string) error {
	outputDir := c.outputPath(hash)
	if _, err := os.Stat(outputDir); os.IsNotExist(err) {
		return nil
	}

	return filepath.WalkDir(outputDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relPath, _ := filepath.Rel(outputDir, path)
		dstPath := filepath.Join(c.workspaceRoot, relPath)

		if d.IsDir() {
			return os.MkdirAll(dstPath, 0755)
		}

		return copyFile(path, dstPath)
	})
}

// Close releases resources.
func (c *LocalCache) Close() error {
	return nil
}

func (c *LocalCache) metaPath(hash string) string {
	return filepath.Join(c.cacheDir, "meta", hash+".json")
}

func (c *LocalCache) outputPath(hash string) string {
	return filepath.Join(c.cacheDir, "outputs", hash)
}

// Hasher computes cache keys for tasks.
type Hasher struct {
	workspaceRoot string
	globalInputs  []string
}

// NewHasher creates a new cache key hasher.
func NewHasher(workspaceRoot string, globalInputs []string) *Hasher {
	return &Hasher{
		workspaceRoot: workspaceRoot,
		globalInputs:  globalInputs,
	}
}

// ComputeTaskHash computes the hash for a task.
func (h *Hasher) ComputeTaskHash(ctx context.Context, project *api.Project, task api.Task, deps []string, extras map[string]string) (string, error) {
	hasher := sha256.New()

	taskConfig := fmt.Sprintf("%s:%s:%s:%v", project.Name, task.Name, task.Command, task.Args)
	hasher.Write([]byte(taskConfig))

	projectDir := filepath.Join(h.workspaceRoot, project.Path)
	inputPatterns := task.Inputs
	if len(inputPatterns) == 0 {
		inputPatterns = []string{"**/*"}
	}

	inputHash, err := h.hashFiles(projectDir, inputPatterns)
	if err != nil {
		return "", fmt.Errorf("failed to hash inputs: %w", err)
	}
	hasher.Write([]byte(inputHash))

	globalHash, err := h.hashFiles(h.workspaceRoot, h.globalInputs)
	if err != nil {
		log.Debug().Err(err).Msg("Failed to hash global inputs")
	}
	hasher.Write([]byte(globalHash))

	sort.Strings(deps)
	for _, dep := range deps {
		hasher.Write([]byte(dep))
	}

	envVars := task.Env
	var envKeys []string
	for k := range envVars {
		envKeys = append(envKeys, k)
	}
	sort.Strings(envKeys)
	for _, k := range envKeys {
		hasher.Write([]byte(fmt.Sprintf("%s=%s", k, os.Getenv(k))))
	}

	var extraKeys []string
	for k := range extras {
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		hasher.Write([]byte(fmt.Sprintf("%s=%s", k, extras[k])))
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func (h *Hasher) hashFiles(baseDir string, patterns []string) (string, error) {
	var files []string

	for _, pattern := range patterns {
		if strings.HasPrefix(pattern, "!") {
			continue
		}

		matches, err := doublestar.Glob(os.DirFS(baseDir), pattern)
		if err != nil {
			continue
		}
		files = append(files, matches...)
	}

	sort.Strings(files)

	seen := make(map[string]bool)
	var uniqueFiles []string
	for _, f := range files {
		if !seen[f] {
			seen[f] = true
			uniqueFiles = append(uniqueFiles, f)
		}
	}

	combined := xxh3.New()
	for _, file := range uniqueFiles {
		fullPath := filepath.Join(baseDir, file)
		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			continue
		}

		content, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}

		_, _ = combined.Write([]byte(file))
		_, _ = combined.Write(content)
	}

	return fmt.Sprintf("%x", combined.Sum(nil)), nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return err
	}

	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relPath, _ := filepath.Rel(src, path)
		dstPath := filepath.Join(dst, relPath)

		if d.IsDir() {
			return os.MkdirAll(dstPath, 0755)
		}

		return copyFile(path, dstPath)
	})
}

// CacheStats holds cache statistics.
type CacheStats struct {
	Entries    int       `json:"entries"`
	Size       int64     `json:"size"`
	OldestTime time.Time `json:"oldest"`
	NewestTime time.Time `json:"newest"`
}

// GetStats returns cache statistics.
func (c *LocalCache) GetStats() (*CacheStats, error) {
	stats := &CacheStats{}

	metaDir := filepath.Join(c.cacheDir, "meta")
	entries, err := os.ReadDir(metaDir)
	if err != nil {
		return nil, err
	}

	stats.Entries = len(entries)

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		stats.Size += info.Size()

		if stats.OldestTime.IsZero() || info.ModTime().Before(stats.OldestTime) {
			stats.OldestTime = info.ModTime()
		}
		if stats.NewestTime.IsZero() || info.ModTime().After(stats.NewestTime) {
			stats.NewestTime = info.ModTime()
		}
	}

	outputDir := filepath.Join(c.cacheDir, "outputs")
	_ = filepath.WalkDir(outputDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err == nil {
			stats.Size += info.Size()
		}
		return nil
	})

	return stats, nil
}

// Prune removes old cache entries.
func (c *LocalCache) Prune(ctx context.Context, maxAge time.Duration, maxSize int64) (int, error) {
	metaDir := filepath.Join(c.cacheDir, "meta")
	entries, err := os.ReadDir(metaDir)
	if err != nil {
		return 0, err
	}

	cutoff := time.Now().Add(-maxAge)
	pruned := 0

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		if info.ModTime().Before(cutoff) {
			hash := strings.TrimSuffix(entry.Name(), ".json")
			if err := c.Delete(ctx, hash); err == nil {
				pruned++
			}
		}
	}

	return pruned, nil
}
