package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"micup.live/server/internal/account"
	"micup.live/server/internal/catalog"
	"micup.live/server/internal/config"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

const (
	maintenanceDefaultSweepBudget = 12 * time.Second
	maintenanceTailReserve        = 8 * time.Second
	maintenanceMinPhaseHeadroom   = 3 * time.Second
	maintenanceCatalogGCGrace     = 15 * time.Minute
	maintenanceCatalogGCLease     = 5 * time.Minute
	maintenanceCatalogGCMaxBatch  = 10
	maintenanceStaleImportAge     = 5 * time.Minute
	maintenancePruneImportAge     = 7 * 24 * time.Hour
	maintenanceCompactionMaxBatch = 5
)

// CatalogVersionLister enumerates catalog versions for unreferenced-asset GC.
type CatalogVersionLister interface {
	ListCatalogVersions(ctx context.Context) ([]*models.CatalogVersion, error)
}

// PendingCompactionLister enumerates songbooks with pending overlay changes.
type PendingCompactionLister interface {
	ListSongbooksWithCatalogChanges(ctx context.Context) ([]string, error)
}

// MaintenanceReport summarizes one scheduled or CLI maintenance pass.
type MaintenanceReport struct {
	RecoveredAccounts  int                         `json:"recovered_accounts"`
	Sweep              store.ExpiredRowSweepReport `json:"sweep"`
	FailedStaleImports int                         `json:"failed_stale_imports"`
	PrunedImportJobs   int                         `json:"pruned_import_jobs"`
	PurgedCatalogs     int                         `json:"purged_catalogs"`
	CompactedSongbooks int                         `json:"compacted_songbooks"`
}

// RunMaintenance recovers interrupted account deletions, sweeps expired rows,
// unwedges stale processing imports, prunes old terminal imports, purges
// unreferenced catalog versions, and compacts pending overlays within the
// caller's deadline budget.
func RunMaintenance(ctx context.Context, cfg config.Config, deps Dependencies) (MaintenanceReport, error) {
	var report MaintenanceReport
	log := logging.FromContext(ctx).With("category", "maintenance")
	now := time.Now().UTC()

	recovered, err := runAccountRecovery(ctx, cfg, deps)
	if err != nil {
		return report, err
	}
	report.RecoveredAccounts = recovered
	if recovered > 0 {
		log.Info("recovered interrupted account deletions", "count", recovered)
	}

	if deps.ExpiredRowSweeper != nil && hasBudget(ctx, maintenanceMinPhaseHeadroom) {
		sweepCtx, cancel := context.WithTimeout(ctx, sweepBudget(ctx))
		sweepReport, sweepErr := deps.ExpiredRowSweeper.SweepExpiredRows(sweepCtx, now)
		cancel()
		if sweepErr != nil {
			return report, fmt.Errorf("sweep expired rows: %w", sweepErr)
		}
		report.Sweep = sweepReport
		log.Info("expired-row sweep finished", "complete", sweepReport.Complete, "deleted", sweepReport.Deleted)
	}

	if deps.ImportJobs != nil && hasBudget(ctx, maintenanceMinPhaseHeadroom) {
		failed, pruned, importErr := cleanImportJobs(ctx, deps.ImportJobs, now)
		if importErr != nil {
			log.Warn("import job maintenance failed", "error", importErr)
		}
		report.FailedStaleImports = failed
		report.PrunedImportJobs = pruned
	}

	if deps.CatalogVersionLister != nil && deps.Catalogs != nil && deps.Songbooks != nil && deps.ManifestWriter != nil && hasBudget(ctx, maintenanceMinPhaseHeadroom) {
		report.PurgedCatalogs = purgeUnreferencedCatalogs(ctx, deps, now)
	}

	if deps.PendingCompactionLister != nil && deps.CatalogJobs != nil && hasBudget(ctx, maintenanceMinPhaseHeadroom) {
		report.CompactedSongbooks = compactPendingOverlays(ctx, deps)
	}

	return report, nil
}

func runAccountRecovery(ctx context.Context, cfg config.Config, deps Dependencies) (int, error) {
	if deps.Auth == nil {
		return 0, nil
	}
	retentionDuration := time.Duration(defaultInt(cfg.QueueRetentionDays, 14)) * 24 * time.Hour
	accountSvc := account.NewService(
		deps.Auth,
		deps.Passkeys,
		deps.Songbooks,
		deps.Events,
		deps.Requests,
		deps.Catalogs,
		deps.CatalogReader,
		deps.CatalogChanges,
		deps.ImportJobs,
		deps.ManifestWriter,
	).WithDeveloperKeys(deps.DeveloperKeys).WithAccess(deps.SongbookAccess)
	accountSvc.QueueRetention = retentionDuration

	recovered, err := accountSvc.RecoverDeletingAccounts(ctx)
	if err != nil {
		return 0, fmt.Errorf("recover deleting accounts: %w", err)
	}
	return recovered, nil
}

func cleanImportJobs(ctx context.Context, jobs store.ImportJobStore, now time.Time) (int, int, error) {
	list, err := jobs.ListImportJobs(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("list import jobs: %w", err)
	}
	staleCutoff := now.Add(-maintenanceStaleImportAge)
	pruneCutoff := now.Add(-maintenancePruneImportAge)
	var failed, pruned int
	for _, job := range list {
		if !hasBudget(ctx, maintenanceMinPhaseHeadroom) {
			break
		}
		jobTime := job.UpdatedAt
		if jobTime.IsZero() {
			jobTime = job.CreatedAt
		}
		if job.Status == models.ImportJobProcessing && jobTime.Before(staleCutoff) {
			if err := jobs.FailImportJob(ctx, job.ID, "import timed out before completion"); err == nil {
				failed++
			}
			continue
		}
		isPrunable := job.Status == models.ImportJobCompleted ||
			job.Status == models.ImportJobFailed ||
			job.Status == models.ImportJobPending ||
			job.Status == models.ImportJobQueued
		if isPrunable && jobTime.Before(pruneCutoff) {
			if err := jobs.DeleteImportJob(ctx, job.ID); err == nil {
				pruned++
			}
		}
	}
	return failed, pruned, nil
}

func activeCatalogVersionIDs(ctx context.Context, songbooks store.SongbookStore) (map[string]struct{}, error) {
	list, err := songbooks.ListSongbooks(ctx)
	if err != nil {
		return nil, err
	}
	referenced := make(map[string]struct{}, len(list))
	for _, sb := range list {
		if sb != nil && sb.CatalogVersionID != "" {
			referenced[sb.CatalogVersionID] = struct{}{}
		}
	}
	return referenced, nil
}

func purgeUnreferencedCatalogs(ctx context.Context, deps Dependencies, now time.Time) int {
	log := logging.FromContext(ctx).With("category", "maintenance")
	referenced, err := activeCatalogVersionIDs(ctx, deps.Songbooks)
	if err != nil {
		log.Warn("list songbooks for catalog GC failed", "error", err)
		return 0
	}
	versions, err := deps.CatalogVersionLister.ListCatalogVersions(ctx)
	if err != nil {
		log.Warn("list catalog versions for GC failed", "error", err)
		return 0
	}
	graceCutoff := now.Add(-maintenanceCatalogGCGrace)
	var purged int
	for _, version := range versions {
		if purged >= maintenanceCatalogGCMaxBatch || !hasBudget(ctx, maintenanceMinPhaseHeadroom) {
			break
		}
		if version == nil || version.CreatedAt.After(graceCutoff) {
			continue
		}
		if _, active := referenced[version.ID]; active {
			continue
		}
		purgeErr := deps.Catalogs.PurgeCatalogVersion(ctx, version.ID, func(prefix string) error {
			return deps.ManifestWriter.DeletePrefix(ctx, prefix)
		}, store.PurgeCatalogOptions{
			LeaseDuration:       maintenanceCatalogGCLease,
			ReleaseLeaseOnError: true,
		})
		if purgeErr == nil {
			purged++
			continue
		}
		if isSkippableCatalogGCErr(purgeErr) {
			continue
		}
		log.Warn("purge unreferenced catalog version failed", "catalog_version_id", version.ID, "error", purgeErr)
	}
	if purged > 0 {
		log.Info("purged unreferenced catalog versions", "count", purged)
	}
	return purged
}

func isSkippableCatalogGCErr(err error) bool {
	return errors.Is(err, store.ErrCatalogVersionInUse) ||
		errors.Is(err, store.ErrCatalogDeletionConflict) ||
		errors.Is(err, os.ErrNotExist)
}

func compactPendingOverlays(ctx context.Context, deps Dependencies) int {
	log := logging.FromContext(ctx).With("category", "maintenance")
	songbookIDs, err := deps.PendingCompactionLister.ListSongbooksWithCatalogChanges(ctx)
	if err != nil {
		log.Warn("list pending catalog compactions failed", "error", err)
		return 0
	}
	var compacted int
	for _, songbookID := range songbookIDs {
		if compacted >= maintenanceCompactionMaxBatch || !hasBudget(ctx, maintenanceMinPhaseHeadroom) {
			break
		}
		if err := deps.CatalogJobs.Enqueue(ctx, catalog.BuildJob{
			SongbookID: songbookID,
			Compaction: true,
		}); err != nil {
			log.Warn("maintenance overlay compaction failed", "songbook_id", songbookID, "error", err)
			continue
		}
		compacted++
	}
	if compacted > 0 {
		log.Info("compacted pending songbook overlays", "count", compacted)
	}
	return compacted
}

func sweepBudget(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return maintenanceDefaultSweepBudget
	}
	remaining := time.Until(deadline) - maintenanceTailReserve
	if remaining < maintenanceMinPhaseHeadroom {
		return maintenanceMinPhaseHeadroom
	}
	if remaining > maintenanceDefaultSweepBudget {
		return maintenanceDefaultSweepBudget
	}
	return remaining
}

func hasBudget(ctx context.Context, needed time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return true
	}
	return time.Until(deadline) > needed
}
