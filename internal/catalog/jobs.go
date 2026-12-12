// Package catalog defines catalog build job messages.
package catalog

import "context"

// BuildJob identifies the songbook and, when available, its source manifest.
type BuildJob struct {
	SongbookID    string `json:"songbook_id"`
	ManifestKey   string `json:"manifest_key,omitempty"`
	Compaction    bool   `json:"compaction,omitempty"`
	PruneMissing  bool   `json:"prune_missing,omitempty"`
	JobGeneration int64  `json:"job_generation,omitempty"`
}

// JobQueue accepts catalog build jobs.
type JobQueue interface {
	Enqueue(context.Context, BuildJob) error
}
