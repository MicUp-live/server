package store

import (
	"context"
	"time"
)

type catalogRevisionKey struct{}

// CatalogRevision is the compilation boundary observed during a catalog read.
type CatalogRevision struct {
	VersionID string
	Cutoff    time.Time
	Overrides map[string]time.Time
}

func WithCatalogRevision(ctx context.Context, snapshot CatalogSnapshot) context.Context {
	revisions := make(map[string]time.Time, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		revisions[change.SongID] = change.UpdatedAt
	}
	return context.WithValue(ctx, catalogRevisionKey{}, CatalogRevision{VersionID: snapshot.VersionID, Cutoff: snapshot.Cutoff, Overrides: revisions})
}

func CatalogRevisionFromContext(ctx context.Context) (CatalogRevision, bool) {
	revision, ok := ctx.Value(catalogRevisionKey{}).(CatalogRevision)
	return revision, ok
}
