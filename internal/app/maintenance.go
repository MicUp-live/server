package app

import (
	"context"
	"fmt"
	"time"

	"micup.live/server/internal/account"
	"micup.live/server/internal/config"
	"micup.live/server/internal/logging"
	"micup.live/server/internal/store"
)

const maintenanceSweepBudget = 20 * time.Second

// MaintenanceReport summarizes one scheduled or CLI maintenance pass.
type MaintenanceReport struct {
	Sweep             store.ExpiredRowSweepReport `json:"sweep"`
	RecoveredAccounts int                         `json:"recovered_accounts"`
}

// RunMaintenance sweeps expired database rows and resumes any interrupted
// account deletions within the API Lambda's timeout budget.
func RunMaintenance(ctx context.Context, cfg config.Config, deps Dependencies) (MaintenanceReport, error) {
	var report MaintenanceReport
	log := logging.FromContext(ctx).With("category", "maintenance")

	if deps.ExpiredRowSweeper != nil {
		sweepCtx, cancel := context.WithTimeout(ctx, maintenanceSweepBudget)
		defer cancel()
		sweepReport, err := deps.ExpiredRowSweeper.SweepExpiredRows(sweepCtx, time.Now().UTC())
		if err != nil {
			return report, fmt.Errorf("sweep expired rows: %w", err)
		}
		report.Sweep = sweepReport
		log.Info("expired-row sweep finished", "complete", sweepReport.Complete, "deleted", sweepReport.Deleted)
	}

	if deps.Auth != nil {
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
			return report, fmt.Errorf("recover deleting accounts: %w", err)
		}
		report.RecoveredAccounts = recovered
		if recovered > 0 {
			log.Info("recovered interrupted account deletions", "count", recovered)
		}
	}

	return report, nil
}
