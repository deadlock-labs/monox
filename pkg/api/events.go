// Package api provides event types for the monox event system.
package api

import "time"

// EventType represents the type of event emitted during execution.
type EventType string

const (
	// Workspace events
	EventWorkspaceLoaded EventType = "workspace:loaded"

	// Graph events
	EventGraphBuilt EventType = "graph:built"

	// Task events
	EventTaskScheduled  EventType = "task:scheduled"
	EventTaskStarted    EventType = "task:started"
	EventTaskOutput     EventType = "task:output"
	EventTaskCompleted  EventType = "task:completed"
	EventTaskFailed     EventType = "task:failed"
	EventTaskSkipped    EventType = "task:skipped"
	EventTaskCacheHit   EventType = "task:cache-hit"
	EventTaskCacheMiss  EventType = "task:cache-miss"
	EventTaskCacheStore EventType = "task:cache-store"

	// Cache events
	EventCacheDownload EventType = "cache:download"
	EventCacheUpload   EventType = "cache:upload"
	EventCacheHit      EventType = "cache:hit"
	EventCacheMiss     EventType = "cache:miss"

	// Run events
	EventRunStarted   EventType = "run:started"
	EventRunCompleted EventType = "run:completed"
	EventRunFailed    EventType = "run:failed"
)

// Event represents a lifecycle event during monox execution.
type Event struct {
	// Type is the event type
	Type EventType `json:"type"`

	// Timestamp is when the event occurred
	Timestamp time.Time `json:"timestamp"`

	// Data contains event-specific payload
	Data any `json:"data,omitempty"`
}

// TaskStartedEvent is emitted when a task begins execution.
type TaskStartedEvent struct {
	ProjectName string `json:"projectName"`
	TaskName    string `json:"taskName"`
	Hash        string `json:"hash"`
	Command     string `json:"command"`
}

// TaskOutputEvent is emitted when a task produces output.
type TaskOutputEvent struct {
	ProjectName string `json:"projectName"`
	TaskName    string `json:"taskName"`
	Stream      string `json:"stream"` // "stdout" or "stderr"
	Data        string `json:"data"`
}

// TaskCompletedEvent is emitted when a task finishes successfully.
type TaskCompletedEvent struct {
	ProjectName string        `json:"projectName"`
	TaskName    string        `json:"taskName"`
	Hash        string        `json:"hash"`
	Duration    time.Duration `json:"duration"`
	CacheHit    bool          `json:"cacheHit"`
}

// TaskFailedEvent is emitted when a task fails.
type TaskFailedEvent struct {
	ProjectName string        `json:"projectName"`
	TaskName    string        `json:"taskName"`
	Hash        string        `json:"hash"`
	Duration    time.Duration `json:"duration"`
	ExitCode    int           `json:"exitCode"`
	Error       string        `json:"error"`
}

// RunStartedEvent is emitted when a run begins.
type RunStartedEvent struct {
	Tasks       []string `json:"tasks"`
	Projects    []string `json:"projects"`
	Parallelism int      `json:"parallelism"`
}

// RunCompletedEvent is emitted when a run completes.
type RunCompletedEvent struct {
	TotalTasks   int           `json:"totalTasks"`
	Succeeded    int           `json:"succeeded"`
	Failed       int           `json:"failed"`
	Cached       int           `json:"cached"`
	Skipped      int           `json:"skipped"`
	Duration     time.Duration `json:"duration"`
	CacheHitRate float64       `json:"cacheHitRate"`
}

// EventHandler is a function that handles events.
type EventHandler func(event Event)

// EventEmitter emits events to registered handlers.
type EventEmitter interface {
	// Emit sends an event to all registered handlers
	Emit(event Event)

	// On registers a handler for a specific event type
	On(eventType EventType, handler EventHandler)

	// OnAll registers a handler for all events
	OnAll(handler EventHandler)

	// Off removes a handler
	Off(eventType EventType, handler EventHandler)
}
