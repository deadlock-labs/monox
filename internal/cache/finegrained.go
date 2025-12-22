// Package cache provides fine-grained file-level caching for monox.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/zeebo/xxh3"
)

// FineGrainedCache provides file-level caching for improved cache hits.
type FineGrainedCache struct {
	cacheDir      string
	workspaceRoot string
	fileHashes    map[string]*FileHash
	manifest      *CacheManifest
	mu            sync.RWMutex
}

// FileHash stores hash information for a single file.
type FileHash struct {
	Path         string    `json:"path"`
	ContentHash  string    `json:"contentHash"`
	ModTime      time.Time `json:"modTime"`
	Size         int64     `json:"size"`
	Dependencies []string  `json:"dependencies,omitempty"`
}

// CacheManifest tracks all cached files and their relationships.
type CacheManifest struct {
	Version   int                   `json:"version"`
	Files     map[string]*FileHash  `json:"files"`
	Tasks     map[string]*TaskCache `json:"tasks"`
	UpdatedAt time.Time             `json:"updatedAt"`
}

// TaskCache stores task-level cache with file granularity.
type TaskCache struct {
	Project     string    `json:"project"`
	Target      string    `json:"target"`
	InputHash   string    `json:"inputHash"`
	OutputHash  string    `json:"outputHash"`
	InputFiles  []FileRef `json:"inputFiles"`
	OutputFiles []FileRef `json:"outputFiles"`
	Duration    int64     `json:"durationMs"`
	CachedAt    time.Time `json:"cachedAt"`
}

// FileRef references a file with its hash.
type FileRef struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
}

// NewFineGrainedCache creates a new fine-grained cache.
func NewFineGrainedCache(cacheDir, workspaceRoot string) (*FineGrainedCache, error) {
	absDir := cacheDir
	if !filepath.IsAbs(cacheDir) {
		absDir = filepath.Join(workspaceRoot, cacheDir)
	}

	dirs := []string{
		filepath.Join(absDir, "files"),
		filepath.Join(absDir, "blobs"),
		filepath.Join(absDir, "meta"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create cache directory: %w", err)
		}
	}

	cache := &FineGrainedCache{
		cacheDir:      absDir,
		workspaceRoot: workspaceRoot,
		fileHashes:    make(map[string]*FileHash),
		manifest: &CacheManifest{
			Version: 1,
			Files:   make(map[string]*FileHash),
			Tasks:   make(map[string]*TaskCache),
		},
	}

	// Load existing manifest
	if err := cache.loadManifest(); err != nil {
		// Ignore if doesn't exist
	}

	return cache, nil
}

func (c *FineGrainedCache) loadManifest() error {
	path := filepath.Join(c.cacheDir, "manifest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	return json.Unmarshal(data, c.manifest)
}

func (c *FineGrainedCache) saveManifest() error {
	c.manifest.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(c.manifest, "", "  ")
	if err != nil {
		return err
	}

	path := filepath.Join(c.cacheDir, "manifest.json")
	return os.WriteFile(path, data, 0644)
}

// HashFile computes the hash of a file with caching.
func (c *FineGrainedCache) HashFile(path string) (*FileHash, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	absPath := path
	if !filepath.IsAbs(path) {
		absPath = filepath.Join(c.workspaceRoot, path)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return nil, err
	}

	// Check if we have a cached hash that's still valid
	relPath, _ := filepath.Rel(c.workspaceRoot, absPath)
	if cached, ok := c.fileHashes[relPath]; ok {
		if cached.ModTime.Equal(info.ModTime()) && cached.Size == info.Size() {
			return cached, nil
		}
	}

	// Compute new hash
	hash, err := c.computeFileHash(absPath)
	if err != nil {
		return nil, err
	}

	fileHash := &FileHash{
		Path:        relPath,
		ContentHash: hash,
		ModTime:     info.ModTime(),
		Size:        info.Size(),
	}

	c.fileHashes[relPath] = fileHash
	c.manifest.Files[relPath] = fileHash

	return fileHash, nil
}

func (c *FineGrainedCache) computeFileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	hasher := xxh3.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// HashFiles computes hashes for multiple files in parallel.
func (c *FineGrainedCache) HashFiles(paths []string) ([]FileRef, error) {
	type result struct {
		idx int
		ref FileRef
		err error
	}

	results := make(chan result, len(paths))
	var wg sync.WaitGroup

	for i, path := range paths {
		wg.Add(1)
		go func(idx int, p string) {
			defer wg.Done()
			hash, err := c.HashFile(p)
			if err != nil {
				results <- result{idx: idx, err: err}
				return
			}
			results <- result{
				idx: idx,
				ref: FileRef{Path: hash.Path, Hash: hash.ContentHash},
			}
		}(i, path)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	refs := make([]FileRef, len(paths))
	for r := range results {
		if r.err != nil {
			return nil, r.err
		}
		refs[r.idx] = r.ref
	}

	return refs, nil
}

// StoreBlob stores a file content by its hash.
func (c *FineGrainedCache) StoreBlob(hash string, content []byte) error {
	// Use first 2 chars for sharding
	dir := filepath.Join(c.cacheDir, "blobs", hash[:2])
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	path := filepath.Join(dir, hash)
	return os.WriteFile(path, content, 0644)
}

// GetBlob retrieves content by hash.
func (c *FineGrainedCache) GetBlob(hash string) ([]byte, error) {
	path := filepath.Join(c.cacheDir, "blobs", hash[:2], hash)
	return os.ReadFile(path)
}

// HasBlob checks if a blob exists.
func (c *FineGrainedCache) HasBlob(hash string) bool {
	path := filepath.Join(c.cacheDir, "blobs", hash[:2], hash)
	_, err := os.Stat(path)
	return err == nil
}

// StoreFile stores a file and returns its hash.
func (c *FineGrainedCache) StoreFile(srcPath string) (string, error) {
	content, err := os.ReadFile(srcPath)
	if err != nil {
		return "", err
	}

	hasher := sha256.New()
	hasher.Write(content)
	hash := hex.EncodeToString(hasher.Sum(nil))

	if err := c.StoreBlob(hash, content); err != nil {
		return "", err
	}

	return hash, nil
}

// RestoreFile restores a file from cache.
func (c *FineGrainedCache) RestoreFile(hash, dstPath string) error {
	content, err := c.GetBlob(hash)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return err
	}

	return os.WriteFile(dstPath, content, 0644)
}

// CacheTask stores a task's outputs with file-level granularity.
func (c *FineGrainedCache) CacheTask(project, target string, inputFiles, outputFiles []string, duration int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Hash input files
	inputRefs, err := c.HashFiles(inputFiles)
	if err != nil {
		return fmt.Errorf("failed to hash input files: %w", err)
	}

	// Store output files and get refs
	outputRefs := make([]FileRef, 0, len(outputFiles))
	for _, outPath := range outputFiles {
		absPath := outPath
		if !filepath.IsAbs(outPath) {
			absPath = filepath.Join(c.workspaceRoot, outPath)
		}

		hash, err := c.StoreFile(absPath)
		if err != nil {
			continue // Skip files that don't exist
		}

		relPath, _ := filepath.Rel(c.workspaceRoot, absPath)
		outputRefs = append(outputRefs, FileRef{Path: relPath, Hash: hash})
	}

	// Compute task hash from inputs
	inputHash := c.computeTaskHash(inputRefs)
	outputHash := c.computeTaskHash(outputRefs)

	taskKey := fmt.Sprintf("%s:%s", project, target)
	c.manifest.Tasks[taskKey] = &TaskCache{
		Project:     project,
		Target:      target,
		InputHash:   inputHash,
		OutputHash:  outputHash,
		InputFiles:  inputRefs,
		OutputFiles: outputRefs,
		Duration:    duration,
		CachedAt:    time.Now(),
	}

	return c.saveManifest()
}

// LookupTask checks if a task can be restored from cache.
func (c *FineGrainedCache) LookupTask(project, target string, inputFiles []string) (*TaskCache, bool, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	taskKey := fmt.Sprintf("%s:%s", project, target)
	cached, ok := c.manifest.Tasks[taskKey]
	if !ok {
		return nil, false, nil
	}

	// Hash current input files
	inputRefs, err := c.HashFiles(inputFiles)
	if err != nil {
		return nil, false, err
	}

	currentHash := c.computeTaskHash(inputRefs)
	if currentHash != cached.InputHash {
		return cached, false, nil
	}

	// Check if all output blobs exist
	for _, ref := range cached.OutputFiles {
		if !c.HasBlob(ref.Hash) {
			return cached, false, nil
		}
	}

	return cached, true, nil
}

// RestoreTask restores outputs from cache.
func (c *FineGrainedCache) RestoreTask(project, target string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	taskKey := fmt.Sprintf("%s:%s", project, target)
	cached, ok := c.manifest.Tasks[taskKey]
	if !ok {
		return fmt.Errorf("task not in cache")
	}

	for _, ref := range cached.OutputFiles {
		dstPath := filepath.Join(c.workspaceRoot, ref.Path)
		if err := c.RestoreFile(ref.Hash, dstPath); err != nil {
			return fmt.Errorf("failed to restore %s: %w", ref.Path, err)
		}
	}

	return nil
}

func (c *FineGrainedCache) computeTaskHash(refs []FileRef) string {
	hasher := sha256.New()
	for _, ref := range refs {
		hasher.Write([]byte(ref.Path))
		hasher.Write([]byte(ref.Hash))
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

// DiffCache provides incremental caching based on file diffs.
type DiffCache struct {
	baseHash     string
	changedFiles map[string]bool
	deletedFiles map[string]bool
	cache        *FineGrainedCache
}

// NewDiffCache creates a diff-based cache.
func NewDiffCache(cache *FineGrainedCache) *DiffCache {
	return &DiffCache{
		changedFiles: make(map[string]bool),
		deletedFiles: make(map[string]bool),
		cache:        cache,
	}
}

// MarkChanged marks a file as changed.
func (d *DiffCache) MarkChanged(path string) {
	d.changedFiles[path] = true
	delete(d.deletedFiles, path)
}

// MarkDeleted marks a file as deleted.
func (d *DiffCache) MarkDeleted(path string) {
	d.deletedFiles[path] = true
	delete(d.changedFiles, path)
}

// IsChanged checks if a file is marked as changed.
func (d *DiffCache) IsChanged(path string) bool {
	return d.changedFiles[path]
}

// GetAffectedTasks returns tasks affected by file changes.
func (d *DiffCache) GetAffectedTasks() []string {
	affected := make(map[string]bool)

	for taskKey, taskCache := range d.cache.manifest.Tasks {
		for _, input := range taskCache.InputFiles {
			if d.changedFiles[input.Path] || d.deletedFiles[input.Path] {
				affected[taskKey] = true
				break
			}
		}
	}

	result := make([]string, 0, len(affected))
	for task := range affected {
		result = append(result, task)
	}
	return result
}

// FineGrainedCacheStats provides fine-grained cache statistics.
type FineGrainedCacheStats struct {
	TotalFiles    int       `json:"totalFiles"`
	TotalBlobs    int       `json:"totalBlobs"`
	TotalTasks    int       `json:"totalTasks"`
	BlobSizeBytes int64     `json:"blobSizeBytes"`
	HitRate       float64   `json:"hitRate"`
	MissRate      float64   `json:"missRate"`
	OldestEntry   time.Time `json:"oldestEntry"`
	NewestEntry   time.Time `json:"newestEntry"`
}

// Stats returns cache statistics.
func (c *FineGrainedCache) Stats() (*FineGrainedCacheStats, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	stats := &FineGrainedCacheStats{
		TotalFiles: len(c.manifest.Files),
		TotalTasks: len(c.manifest.Tasks),
	}

	// Count blobs and size
	blobDir := filepath.Join(c.cacheDir, "blobs")
	filepath.Walk(blobDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		stats.TotalBlobs++
		stats.BlobSizeBytes += info.Size()
		return nil
	})

	// Find oldest and newest entries
	for _, task := range c.manifest.Tasks {
		if stats.OldestEntry.IsZero() || task.CachedAt.Before(stats.OldestEntry) {
			stats.OldestEntry = task.CachedAt
		}
		if task.CachedAt.After(stats.NewestEntry) {
			stats.NewestEntry = task.CachedAt
		}
	}

	return stats, nil
}

// Prune removes old cache entries.
func (c *FineGrainedCache) Prune(maxAge time.Duration, maxSize int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	cutoff := time.Now().Add(-maxAge)

	// Remove old tasks
	for key, task := range c.manifest.Tasks {
		if task.CachedAt.Before(cutoff) {
			delete(c.manifest.Tasks, key)
		}
	}

	// Collect referenced blobs
	usedBlobs := make(map[string]bool)
	for _, task := range c.manifest.Tasks {
		for _, ref := range task.OutputFiles {
			usedBlobs[ref.Hash] = true
		}
	}

	// Remove unreferenced blobs
	blobDir := filepath.Join(c.cacheDir, "blobs")
	filepath.Walk(blobDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		hash := filepath.Base(path)
		if !usedBlobs[hash] {
			os.Remove(path)
		}
		return nil
	})

	return c.saveManifest()
}

// Close closes the cache.
func (c *FineGrainedCache) Close() error {
	return c.saveManifest()
}
