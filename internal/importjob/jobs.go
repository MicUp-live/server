package importjob

// Job identifies a manifest-backed Assistant Importer job.
type Job struct {
	ID           string `json:"id"`
	ManifestKey  string `json:"manifest_key"`
	PruneMissing bool   `json:"prune_missing"`
	Generation   int64  `json:"generation,omitempty"`
}
