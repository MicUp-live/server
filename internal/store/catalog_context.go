package store

import (
	"context"
	"time"
)

type catalogRevisionKey struct{}
type privateLocationsKey struct{}

// CatalogRevision is the compilation boundary observed during a catalog read.
type CatalogRevision struct {
	VersionID        string
	Cutoff           time.Time
	PrivateLocations PrivateLocationsRef
	Overrides        map[string]time.Time
}

func WithCatalogRevision(ctx context.Context, snapshot CatalogSnapshot) context.Context {
	revisions := make(map[string]time.Time, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		revisions[change.SongID] = change.UpdatedAt
	}
	return context.WithValue(ctx, catalogRevisionKey{}, CatalogRevision{
		VersionID:        snapshot.VersionID,
		Cutoff:           snapshot.Cutoff,
		PrivateLocations: snapshot.PrivateLocations,
		Overrides:        revisions,
	})
}

func CatalogRevisionFromContext(ctx context.Context) (CatalogRevision, bool) {
	revision, ok := ctx.Value(catalogRevisionKey{}).(CatalogRevision)
	return revision, ok
}

// WithPrivateLocations binds an active private locations pointer for catalog readers.
func WithPrivateLocations(ctx context.Context, ref PrivateLocationsRef) context.Context {
	return context.WithValue(ctx, privateLocationsKey{}, ref)
}

// PrivateLocationsFromContext retrieves the bound private locations pointer if present.
func PrivateLocationsFromContext(ctx context.Context) (PrivateLocationsRef, bool) {
	ref, ok := ctx.Value(privateLocationsKey{}).(PrivateLocationsRef)
	return ref, ok
}
