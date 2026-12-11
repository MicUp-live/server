package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

type gcTarget struct {
	store  gcStore
	s3c    s3Client
	bucket string
	dryRun bool
	cutoff time.Time
	grace  time.Duration
}

func (t gcTarget) pruneUnreferencedCatalogs(ctx context.Context, books []*models.Songbook, versions []*models.CatalogVersion) int {
	refs := map[string]bool{}
	for _, b := range books {
		if b.CatalogVersionID != "" {
			refs[b.CatalogVersionID] = true
		}
	}

	if len(books) == 0 && len(versions) > 0 {
		logging.FromContext(ctx).Warn("0 songbooks found but catalog versions exist; skipping unreferenced catalog pruning to avoid accidental data loss", "category", "gc_safety", "catalog_versions", len(versions))
		return 0
	}

	unrefCount := 0
	now := time.Now().UTC()
	for _, v := range versions {
		if !isUnreferencedCatalogCandidate(v, refs, t.cutoff, now) {
			continue
		}
		prefix := strings.Trim(v.AssetPrefix, "/")
		if prefix == "" {
			continue
		}
		unrefCount++
		logging.FromContext(ctx).Info("candidate unreferenced catalog", "catalog_version_id", v.ID, "status", v.Status, "prefix", prefix)
		if !t.dryRun {
			t.purgeCatalogVersion(ctx, v.ID)
		}
	}
	return unrefCount
}

func isUnreferencedCatalogCandidate(v *models.CatalogVersion, refs map[string]bool, cutoff, now time.Time) bool {
	if refs[v.ID] || v.Status == models.CatalogVersionBuilding {
		return false
	}
	if v.Status == models.CatalogVersionReady && v.CreatedAt.After(cutoff) {
		return false
	}
	if v.Status == models.CatalogVersionDeleting && v.LeaseExpiresAt.After(now) {
		return false
	}
	return true
}

func (t gcTarget) purgeCatalogVersion(ctx context.Context, versionID string) {
	err := t.store.PurgeCatalogVersion(ctx, versionID, func(assetPrefix string) error {
		return deletePrefix(ctx, t.s3c, t.bucket, assetPrefix)
	})
	if err == nil {
		return
	}
	if errors.Is(err, store.ErrCatalogVersionInUse) {
		logging.FromContext(ctx).Info("candidate catalog is in use; skipped deletion", "catalog_version_id", versionID)
		return
	}
	logging.FromContext(ctx).Error("failed to purge catalog version", "catalog_version_id", versionID, "error", err)
}

func (t gcTarget) pruneOrphanPrefixes(ctx context.Context, versions []*models.CatalogVersion) (int, error) {
	// Inventory S3 directly as well: an interrupted publish or a deleted
	// metadata record can leave a complete catalog prefix with no DynamoDB row.
	known := map[string]bool{}
	for _, v := range versions {
		known[strings.Trim(v.AssetPrefix, "/")] = true
	}
	prefixes, err := listCatalogPrefixes(ctx, t.s3c, t.bucket)
	if err != nil {
		return 0, fmt.Errorf("list catalog prefixes: %w", err)
	}

	orphanPrefixCount := 0
	for _, prefix := range prefixes {
		if known[prefix] {
			continue
		}
		withinGrace, err := isPrefixWithinGrace(ctx, t.s3c, t.bucket, prefix, t.cutoff)
		if err != nil {
			logging.FromContext(ctx).Warn("failed to check grace period for prefix; skipping", "prefix", prefix, "error", err)
			continue
		}
		if withinGrace {
			logging.FromContext(ctx).Debug("orphan catalog prefix is within grace period; skipping", "prefix", prefix, "grace", t.grace)
			continue
		}
		orphanPrefixCount++
		logging.FromContext(ctx).Info("candidate orphan catalog prefix", "prefix", prefix)
		if !t.dryRun {
			t.purgeOrphanPrefix(ctx, prefix)
		}
	}
	return orphanPrefixCount, nil
}

func (t gcTarget) purgeOrphanPrefix(ctx context.Context, prefix string) {
	err := t.store.PurgeOrphanCatalogPrefix(ctx, prefix, func(assetPrefix string) error {
		return deletePrefix(ctx, t.s3c, t.bucket, assetPrefix)
	})
	if err == nil {
		return
	}
	if errors.Is(err, store.ErrCatalogDeletionConflict) || errors.Is(err, store.ErrCatalogVersionInUse) {
		logging.FromContext(ctx).Info("orphan catalog prefix is active or referenced; skipped deletion", "prefix", prefix, "error", err)
		return
	}
	logging.FromContext(ctx).Error("failed to delete orphan assets", "prefix", prefix, "error", err)
}

func (t gcTarget) pruneOrphanImports(ctx context.Context, jobs []*models.ImportJob) (int, error) {
	activeImports := map[string]bool{}
	for _, job := range jobs {
		if job.Status == models.ImportJobQueued || job.Status == models.ImportJobProcessing {
			activeImports[job.ManifestKey] = true
		}
	}
	objects, err := listObjects(ctx, t.s3c, t.bucket, "imports/")
	if err != nil {
		return 0, fmt.Errorf("list imports objects: %w", err)
	}

	orphanImportCount := 0
	for _, object := range objects {
		if activeImports[object.Key] {
			continue
		}
		if object.LastModified.After(t.cutoff) {
			logging.FromContext(ctx).Debug("orphan import is within grace period; skipping", "key", object.Key, "grace", t.grace)
			continue
		}
		orphanImportCount++
		logging.FromContext(ctx).Info("candidate orphan import", "key", object.Key)
		if t.dryRun {
			continue
		}
		if err := deleteObject(ctx, t.s3c, t.bucket, object.Key); err != nil {
			logging.FromContext(ctx).Error("failed to delete orphan import", "key", object.Key, "error", err)
		}
	}
	return orphanImportCount, nil
}

func (t gcTarget) pruneStaleImportJobs(ctx context.Context, jobs []*models.ImportJob) int {
	staleJobCount := 0
	for _, job := range jobs {
		if (job.Status == models.ImportJobQueued || job.Status == models.ImportJobProcessing) || job.UpdatedAt.After(t.cutoff) {
			continue
		}
		staleJobCount++
		logging.FromContext(ctx).Info("candidate stale import job", "job_id", job.ID, "status", job.Status, "manifest_key", job.ManifestKey)
		if t.dryRun {
			continue
		}
		if err := t.store.DeleteImportJob(ctx, job.ID); err != nil {
			logging.FromContext(ctx).Error("failed to delete stale import job", "job_id", job.ID, "error", err)
		}
	}
	return staleJobCount
}

func (t gcTarget) pruneOrphanPrivateObjects(ctx context.Context, books []*models.Songbook, versions []*models.CatalogVersion) (int, error) {
	if len(books) == 0 && len(versions) > 0 {
		return 0, nil
	}
	var committed map[string]store.PrivateLocationsRef
	if locStore, ok := t.store.(store.PrivateLocationsStore); ok {
		var err error
		committed, err = locStore.ListActivePrivateLocations(ctx)
		if err != nil {
			return 0, fmt.Errorf("list active private locations: %w", err)
		}
	}
	activePrivateLocations := buildActivePrivateLocations(books, committed)
	privObjs, err := listObjects(ctx, t.s3c, t.bucket, "private/songbooks/")
	if err != nil {
		return 0, fmt.Errorf("list private songbook objects: %w", err)
	}
	orphanPrivateCount := 0
	for _, object := range privObjs {
		if activePrivateLocations[object.Key] || object.LastModified.After(t.cutoff) {
			continue
		}
		orphanPrivateCount++
		logging.FromContext(ctx).Info("candidate orphan private object", "key", object.Key)
		if t.dryRun {
			continue
		}
		if err := deleteObject(ctx, t.s3c, t.bucket, object.Key); err != nil {
			logging.FromContext(ctx).Error("failed to delete orphan private object", "key", object.Key, "error", err)
		}
	}
	return orphanPrivateCount, nil
}

func buildActivePrivateLocations(books []*models.Songbook, committed map[string]store.PrivateLocationsRef) map[string]bool {
	active := map[string]bool{}
	for _, book := range books {
		if book == nil || book.ID == "" {
			continue
		}
		if ref, ok := committed[book.ID]; ok && ref.Committed {
			if ref.Key != "" {
				active[ref.Key] = true
			}
			continue
		}
		if book.CatalogVersionID != "" {
			active["private/songbooks/"+book.ID+"/"+book.CatalogVersionID+"/locations.json.gz"] = true
		}
	}
	return active
}
