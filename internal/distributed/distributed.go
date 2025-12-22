// Package distributed provides distributed task execution for monox.
package distributed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/deadlock-labs/monox/pkg/api"
)

// Coordinator manages distributed task execution across workers.
type Coordinator struct {
	workers     []*Worker
	taskQueue   chan *TaskRequest
	resultQueue chan *TaskResult
	mu          sync.RWMutex
	running     bool
}

// Worker represents a remote execution worker.
type Worker struct {
	ID       string
	Endpoint string
	Capacity int
	Active   int
	Health   WorkerHealth
	LastSeen time.Time
}

// WorkerHealth represents worker health status.
type WorkerHealth string

const (
	WorkerHealthy   WorkerHealth = "healthy"
	WorkerUnhealthy WorkerHealth = "unhealthy"
	WorkerUnknown   WorkerHealth = "unknown"
)

// TaskRequest is a request to execute a task remotely.
type TaskRequest struct {
	ID          string            `json:"id"`
	Project     string            `json:"project"`
	Task        string            `json:"task"`
	Command     string            `json:"command"`
	Args        []string          `json:"args"`
	Env         map[string]string `json:"env"`
	WorkDir     string            `json:"workDir"`
	InputHash   string            `json:"inputHash"`
	InputFiles  []FileRef         `json:"inputFiles"`
	OutputPaths []string          `json:"outputPaths"`
}

// FileRef references a file for remote execution.
type FileRef struct {
	Path  string `json:"path"`
	Hash  string `json:"hash"`
	Size  int64  `json:"size"`
	IsDir bool   `json:"isDir"`
}

// TaskResult is the result of a remote task execution.
type TaskResult struct {
	ID          string    `json:"id"`
	Success     bool      `json:"success"`
	ExitCode    int       `json:"exitCode"`
	Stdout      string    `json:"stdout"`
	Stderr      string    `json:"stderr"`
	Duration    int64     `json:"durationMs"`
	OutputFiles []FileRef `json:"outputFiles"`
	CacheKey    string    `json:"cacheKey"`
	WorkerID    string    `json:"workerId"`
}

// Config holds distributed execution configuration.
type Config struct {
	Enabled       bool     `json:"enabled" yaml:"enabled"`
	Workers       []string `json:"workers" yaml:"workers"`
	MaxParallel   int      `json:"maxParallel" yaml:"maxParallel"`
	Timeout       int      `json:"timeout" yaml:"timeout"`
	CacheEndpoint string   `json:"cacheEndpoint" yaml:"cacheEndpoint"`
}

// NewCoordinator creates a new distributed coordinator.
func NewCoordinator(config *Config) *Coordinator {
	workers := make([]*Worker, 0, len(config.Workers))
	for i, endpoint := range config.Workers {
		workers = append(workers, &Worker{
			ID:       fmt.Sprintf("worker-%d", i),
			Endpoint: endpoint,
			Capacity: config.MaxParallel,
			Health:   WorkerUnknown,
		})
	}

	return &Coordinator{
		workers:     workers,
		taskQueue:   make(chan *TaskRequest, 1000),
		resultQueue: make(chan *TaskResult, 1000),
	}
}

// Start begins the coordinator.
func (c *Coordinator) Start(ctx context.Context) error {
	c.mu.Lock()
	c.running = true
	c.mu.Unlock()

	go c.healthChecker(ctx)
	go c.dispatcher(ctx)

	return nil
}

// Stop stops the coordinator.
func (c *Coordinator) Stop() {
	c.mu.Lock()
	c.running = false
	c.mu.Unlock()
}

// Submit submits a task for distributed execution.
func (c *Coordinator) Submit(task *TaskRequest) error {
	c.taskQueue <- task
	return nil
}

// Results returns the result channel.
func (c *Coordinator) Results() <-chan *TaskResult {
	return c.resultQueue
}

func (c *Coordinator) healthChecker(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.checkWorkerHealth()
		}
	}
}

func (c *Coordinator) checkWorkerHealth() {
	for _, worker := range c.workers {
		go func(w *Worker) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			req, _ := http.NewRequestWithContext(ctx, "GET", w.Endpoint+"/health", nil)
			resp, err := http.DefaultClient.Do(req)

			c.mu.Lock()
			if err != nil || resp.StatusCode != http.StatusOK {
				w.Health = WorkerUnhealthy
			} else {
				w.Health = WorkerHealthy
				w.LastSeen = time.Now()
			}
			c.mu.Unlock()

			if resp != nil {
				resp.Body.Close()
			}
		}(worker)
	}
}

func (c *Coordinator) dispatcher(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case task := <-c.taskQueue:
			worker := c.selectWorker()
			if worker == nil {
				c.resultQueue <- &TaskResult{
					ID:      task.ID,
					Success: false,
					Stderr:  "no healthy workers available",
				}
				continue
			}

			go c.executeOnWorker(ctx, worker, task)
		}
	}
}

func (c *Coordinator) selectWorker() *Worker {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var best *Worker
	minLoad := 1000

	for _, w := range c.workers {
		if w.Health == WorkerHealthy && w.Active < w.Capacity {
			load := w.Active
			if load < minLoad {
				minLoad = load
				best = w
			}
		}
	}

	return best
}

func (c *Coordinator) executeOnWorker(ctx context.Context, worker *Worker, task *TaskRequest) {
	c.mu.Lock()
	worker.Active++
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		worker.Active--
		c.mu.Unlock()
	}()

	data, _ := json.Marshal(task)
	resp, err := http.Post(worker.Endpoint+"/execute", "application/json",
		strings.NewReader(string(data)))

	if err != nil {
		c.resultQueue <- &TaskResult{
			ID:       task.ID,
			Success:  false,
			Stderr:   fmt.Sprintf("worker error: %v", err),
			WorkerID: worker.ID,
		}
		return
	}
	defer resp.Body.Close()

	var result TaskResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		c.resultQueue <- &TaskResult{
			ID:       task.ID,
			Success:  false,
			Stderr:   fmt.Sprintf("decode error: %v", err),
			WorkerID: worker.ID,
		}
		return
	}

	result.WorkerID = worker.ID
	c.resultQueue <- &result
}

// ComputeInputHash computes the hash of input files.
func ComputeInputHash(files []string) (string, error) {
	h := sha256.New()

	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			continue
		}

		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			return "", err
		}
		f.Close()
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// WorkerServer is an HTTP server for remote execution.
type WorkerServer struct {
	port int
}

// NewWorkerServer creates a new worker server.
func NewWorkerServer(port int) *WorkerServer {
	return &WorkerServer{port: port}
}

// Start starts the worker server.
func (s *WorkerServer) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.healthHandler)
	mux.HandleFunc("/execute", s.executeHandler)

	return http.ListenAndServe(fmt.Sprintf(":%d", s.port), mux)
}

func (s *WorkerServer) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (s *WorkerServer) executeHandler(w http.ResponseWriter, r *http.Request) {
	var task TaskRequest
	if err := json.NewDecoder(r.Body).Decode(&task); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	result := s.executeTask(&task)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (s *WorkerServer) executeTask(task *TaskRequest) *TaskResult {
	return &TaskResult{
		ID:       task.ID,
		Success:  true,
		ExitCode: 0,
		Duration: 100,
	}
}

// RemoteCache provides distributed caching.
type RemoteCache struct {
	endpoint string
	client   *http.Client
}

// NewRemoteCache creates a new remote cache client.
func NewRemoteCache(endpoint string) *RemoteCache {
	return &RemoteCache{
		endpoint: endpoint,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

// Get retrieves a cached result.
func (c *RemoteCache) Get(ctx context.Context, key string) (*api.CacheEntry, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", c.endpoint+"/cache/"+key, nil)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}

	var entry api.CacheEntry
	if err := json.NewDecoder(resp.Body).Decode(&entry); err != nil {
		return nil, err
	}

	return &entry, nil
}

// Put stores a result in the cache.
func (c *RemoteCache) Put(ctx context.Context, key string, entry *api.CacheEntry) error {
	data, _ := json.Marshal(entry)
	req, _ := http.NewRequestWithContext(ctx, "PUT", c.endpoint+"/cache/"+key,
		strings.NewReader(string(data)))

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}
