package account

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"micup.live/server/internal/logging"
	"micup.live/server/internal/models"
	"micup.live/server/internal/store"
)

func (s *Service) beginAccountDeletion(ctx context.Context, user *models.User, catalogVersionsToPurge []string) ([]string, error) {
	if s.Auth == nil {
		return catalogVersionsToPurge, nil
	}
	updated, err := s.Auth.BeginAccountDeletion(ctx, user.ID, catalogVersionsToPurge)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Error("failed marking user for deletion", "category", "privacy", "user_id", user.ID, "error", err)
		return nil, &CascadeError{Step: "begin_deletion", Message: "failed to mark account for deletion", Err: err}
	}
	if updated != nil {
		user.Deleting = updated.Deleting
		user.DeletionEpoch = updated.DeletionEpoch
		user.DeletionStartedAt = updated.DeletionStartedAt
		user.AuthEpoch = updated.AuthEpoch
		catalogVersionsToPurge = mergeCatalogVersionIDs(catalogVersionsToPurge, updated.PendingCatalogVersions)
		user.PendingCatalogVersions = catalogVersionsToPurge
	}
	return catalogVersionsToPurge, nil
}

func (s *Service) deleteAuthSessions(ctx context.Context, userID string, catalogVersionsToPurge []string) error {
	if s.Auth == nil {
		return nil
	}
	if err := s.Auth.DeleteAuthSessionsForUser(ctx, userID); err != nil {
		logging.FromContext(ctx).Error("failed deleting sessions", "category", "privacy", "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "auth_sessions", "failed to delete sessions", err, catalogVersionsToPurge)
	}
	return nil
}

func (s *Service) deleteUserPasskeys(ctx context.Context, userID string, catalogVersionsToPurge []string) error {
	if s.Passkeys == nil {
		return nil
	}
	creds, err := s.Passkeys.ListPasskeyCredentialsForUser(ctx, userID)
	if err != nil {
		logging.FromContext(ctx).Error("failed listing passkeys", "category", "privacy", "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "list_passkeys", "failed to list passkeys", err, catalogVersionsToPurge)
	}
	for _, cred := range creds {
		if err := s.Passkeys.DeletePasskeyCredential(ctx, cred.ID, userID); err != nil && !errors.Is(err, os.ErrNotExist) {
			logging.FromContext(ctx).Error("failed deleting passkey", "category", "privacy", "passkey_id", cred.ID, "user_id", userID, "error", err)
			return s.failCascade(ctx, userID, "delete_passkeys", "failed to delete passkey credentials", err, catalogVersionsToPurge)
		}
	}
	return nil
}

func (s *Service) deleteUserDeveloperKeys(ctx context.Context, userID string, catalogVersionsToPurge []string) error {
	if s.DeveloperKeys == nil {
		return nil
	}
	keys, err := s.DeveloperKeys.ListDeveloperKeys(ctx, userID)
	if err != nil {
		logging.FromContext(ctx).Error("failed listing developer keys", "category", "privacy", "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "list_developer_keys", "failed to list developer keys", err, catalogVersionsToPurge)
	}
	for _, key := range keys {
		if err := s.DeveloperKeys.RevokeDeveloperKey(ctx, key.ID, userID); err != nil && !errors.Is(err, os.ErrNotExist) {
			logging.FromContext(ctx).Error("failed revoking developer key", "category", "privacy", "key_id", key.ID, "user_id", userID, "error", err)
			return s.failCascade(ctx, userID, "delete_developer_keys", "failed to delete developer keys", err, catalogVersionsToPurge)
		}
	}
	return nil
}

func (s *Service) deleteUserEvents(ctx context.Context, userID string, catalogVersionsToPurge []string) error {
	if s.Events == nil {
		return nil
	}
	events, err := s.Events.ListEventsByOwner(ctx, userID)
	if err != nil {
		logging.FromContext(ctx).Error("failed listing events", "category", "privacy", "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "list_events", "failed to list events", err, catalogVersionsToPurge)
	}
	for _, ev := range events {
		if err := s.deleteSingleEvent(ctx, userID, ev.ID, catalogVersionsToPurge); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) deleteSingleEvent(ctx context.Context, userID, eventID string, catalogVersionsToPurge []string) error {
	if err := s.Events.BeginEventDeletion(ctx, eventID); err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Error("failed setting deletion barrier on event", "category", "privacy", "event_id", eventID, "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "begin_event_deletion", "failed to begin event deletion", err, catalogVersionsToPurge)
	}
	if err := s.deleteEventRequests(ctx, userID, eventID, catalogVersionsToPurge); err != nil {
		return err
	}
	if err := s.Events.DeleteEvent(ctx, eventID); err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Error("failed deleting event", "category", "privacy", "event_id", eventID, "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "delete_events", "failed to delete events", err, catalogVersionsToPurge)
	}
	return nil
}

func (s *Service) deleteEventRequests(ctx context.Context, userID, eventID string, catalogVersionsToPurge []string) error {
	if s.Requests == nil {
		return nil
	}
	reqs, err := s.Requests.ListRequestsByEvent(ctx, eventID)
	if err != nil {
		logging.FromContext(ctx).Error("failed listing requests for event", "category", "privacy", "event_id", eventID, "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "list_requests", "failed to list event requests", err, catalogVersionsToPurge)
	}
	for _, rq := range reqs {
		if err := s.Requests.DeleteRequest(ctx, rq.ID); err != nil && !errors.Is(err, os.ErrNotExist) {
			logging.FromContext(ctx).Error("failed deleting song request", "category", "privacy", "song_request_id", rq.ID, "event_id", eventID, "error", err)
			return s.failCascade(ctx, userID, "delete_requests", "failed to delete event requests", err, catalogVersionsToPurge)
		}
	}
	return nil
}

func (s *Service) deleteUserSongbooks(ctx context.Context, user *models.User, catalogVersionsToPurge []string) ([]string, error) {
	if s.Songbooks == nil {
		return catalogVersionsToPurge, nil
	}
	books, err := s.Songbooks.ListSongbooksByOwner(ctx, user.ID)
	if err != nil {
		logging.FromContext(ctx).Error("failed listing songbooks", "category", "privacy", "user_id", user.ID, "error", err)
		return nil, s.failCascade(ctx, user.ID, "list_songbooks", "failed to list songbooks", err, catalogVersionsToPurge)
	}
	for _, book := range books {
		catalogVersionsToPurge, err = s.deleteSingleSongbook(ctx, user, book.ID, catalogVersionsToPurge)
		if err != nil {
			return nil, err
		}
	}
	return catalogVersionsToPurge, nil
}

func (s *Service) deleteSingleSongbook(ctx context.Context, user *models.User, bookID string, catalogVersionsToPurge []string) ([]string, error) {
	frozenBook, err := s.Songbooks.BeginSongbookDeletion(ctx, bookID)
	if errors.Is(err, os.ErrNotExist) {
		return catalogVersionsToPurge, nil
	}
	if err != nil {
		logging.FromContext(ctx).Error("failed setting deletion barrier on songbook", "category", "privacy", "songbook_id", bookID, "user_id", user.ID, "error", err)
		return nil, s.failCascade(ctx, user.ID, "begin_songbook_deletion", "failed to begin songbook deletion", err, catalogVersionsToPurge)
	}
	if frozenBook == nil {
		err := fmt.Errorf("songbook %s deletion barrier returned nil frozen state", bookID)
		logging.FromContext(ctx).Error("failed setting deletion barrier on songbook", "category", "privacy", "songbook_id", bookID, "user_id", user.ID, "error", err)
		return nil, s.failCascade(ctx, user.ID, "begin_songbook_deletion", "failed to begin songbook deletion", err, catalogVersionsToPurge)
	}
	if err := s.cleanupOwnedSongbookCollaboration(ctx, frozenBook); err != nil {
		return nil, s.failCascade(ctx, user.ID, "cleanup_songbook_collaboration", "failed to clean up songbook collaboration", err, catalogVersionsToPurge)
	}

	catalogVersionsToPurge, err = s.recordFrozenBookCatalogVersion(ctx, user, frozenBook.CatalogVersionID, catalogVersionsToPurge)
	if err != nil {
		return nil, err
	}
	if err := s.deleteSongbookCatalogChanges(ctx, user.ID, bookID, catalogVersionsToPurge); err != nil {
		return nil, err
	}
	if err := s.deleteSongbookImportJobs(ctx, user.ID, bookID, catalogVersionsToPurge); err != nil {
		return nil, err
	}
	if err := s.deleteSongbookPrivateLocations(ctx, user.ID, bookID, catalogVersionsToPurge); err != nil {
		return nil, err
	}
	if err := s.Songbooks.DeleteSongbook(ctx, bookID); err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Error("failed deleting songbook", "category", "privacy", "songbook_id", bookID, "user_id", user.ID, "error", err)
		return nil, s.failCascade(ctx, user.ID, "delete_songbooks", "failed to delete songbooks", err, catalogVersionsToPurge)
	}
	return catalogVersionsToPurge, nil
}

func (s *Service) recordFrozenBookCatalogVersion(ctx context.Context, user *models.User, catalogVersionID string, catalogVersionsToPurge []string) ([]string, error) {
	if catalogVersionID == "" {
		return catalogVersionsToPurge, nil
	}
	newVersions := mergeCatalogVersionIDs(catalogVersionsToPurge, []string{catalogVersionID})
	if len(newVersions) <= len(catalogVersionsToPurge) {
		return catalogVersionsToPurge, nil
	}
	catalogVersionsToPurge = newVersions
	user.PendingCatalogVersions = catalogVersionsToPurge
	if s.Auth == nil {
		return catalogVersionsToPurge, nil
	}
	updated, err := s.Auth.BeginAccountDeletion(ctx, user.ID, catalogVersionsToPurge)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Error("failed recording pending catalog versions", "category", "privacy", "user_id", user.ID, "error", err)
		return nil, s.failCascade(ctx, user.ID, "record_catalog_versions", "failed to record pending catalog versions", err, catalogVersionsToPurge)
	}
	if updated != nil {
		catalogVersionsToPurge = mergeCatalogVersionIDs(catalogVersionsToPurge, updated.PendingCatalogVersions)
		user.PendingCatalogVersions = catalogVersionsToPurge
	}
	return catalogVersionsToPurge, nil
}

func (s *Service) deleteSongbookCatalogChanges(ctx context.Context, userID, bookID string, catalogVersionsToPurge []string) error {
	if s.CatalogChanges == nil {
		return nil
	}
	if snapshots, ok := s.CatalogChanges.(store.CatalogSnapshotStore); ok {
		if err := snapshots.PurgeRetiredCatalogChanges(ctx, bookID); err != nil {
			return s.failCascade(ctx, userID, "delete_catalog_changes", "failed to purge retired catalog changes", err, catalogVersionsToPurge)
		}
	}
	changes, err := s.CatalogChanges.ListCatalogChanges(ctx, bookID)
	if err != nil {
		logging.FromContext(ctx).Error("failed listing catalog changes", "category", "privacy", "songbook_id", bookID, "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "list_catalog_changes", "failed to list catalog changes", err, catalogVersionsToPurge)
	}
	for _, change := range changes {
		if err := s.CatalogChanges.DeleteCatalogChange(ctx, bookID, change.SongID, time.Time{}); err != nil && !errors.Is(err, os.ErrNotExist) {
			logging.FromContext(ctx).Error("failed deleting catalog change", "category", "privacy", "songbook_id", bookID, "song_id", change.SongID, "error", err)
			return s.failCascade(ctx, userID, "delete_catalog_changes", "failed to delete catalog changes", err, catalogVersionsToPurge)
		}
	}
	return nil
}

func (s *Service) deleteSongbookImportJobs(ctx context.Context, userID, bookID string, catalogVersionsToPurge []string) error {
	if s.ImportJobs == nil {
		return nil
	}
	jobs, err := s.ImportJobs.ListImportJobsBySongbook(ctx, bookID)
	if err != nil {
		logging.FromContext(ctx).Error("failed listing import jobs", "category", "privacy", "songbook_id", bookID, "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "list_import_jobs", "failed to list import jobs", err, catalogVersionsToPurge)
	}
	for _, job := range jobs {
		if err := s.deleteSingleImportJob(ctx, userID, job, catalogVersionsToPurge); err != nil {
			return err
		}
	}
	return nil
}

// Host file paths must not outlive the songbook row; catalog-gc only sweeps them weekly.
func (s *Service) deleteSongbookPrivateLocations(ctx context.Context, userID, bookID string, catalogVersionsToPurge []string) error {
	if s.Assets == nil {
		return nil
	}
	if err := s.Assets.DeletePrefix(ctx, store.PrivateSongbookPrefix(bookID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Error("failed deleting private songbook locations", "category", "privacy", "songbook_id", bookID, "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "delete_private_locations", "failed to delete private songbook locations", err, catalogVersionsToPurge)
	}
	return nil
}

func (s *Service) deleteSingleImportJob(ctx context.Context, userID string, job *models.ImportJob, catalogVersionsToPurge []string) error {
	if job.ManifestKey != "" && s.Assets != nil {
		if err := s.Assets.DeleteKey(ctx, job.ManifestKey); err != nil && !errors.Is(err, os.ErrNotExist) {
			logging.FromContext(ctx).Error("failed deleting import manifest key", "category", "privacy", "job_id", job.ID, "manifest_key", job.ManifestKey, "user_id", userID, "error", err)
			return s.failCascade(ctx, userID, "delete_import_assets", "failed to delete import manifest assets", err, catalogVersionsToPurge)
		}
	}
	if err := s.ImportJobs.DeleteImportJob(ctx, job.ID); err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Error("failed deleting import job", "category", "privacy", "job_id", job.ID, "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "delete_import_jobs", "failed to delete import jobs", err, catalogVersionsToPurge)
	}
	return nil
}

func (s *Service) purgeUserCatalogVersions(ctx context.Context, user *models.User, catalogVersionsToPurge []string) error {
	if s.Catalogs == nil || len(catalogVersionsToPurge) == 0 {
		return nil
	}
	for _, versionID := range catalogVersionsToPurge {
		if err := s.purgeAndRecordCatalogVersion(ctx, user.ID, versionID, catalogVersionsToPurge); err != nil {
			return err
		}
	}
	user.PendingCatalogVersions = nil
	return nil
}

func (s *Service) purgeAndRecordCatalogVersion(ctx context.Context, userID, versionID string, catalogVersionsToPurge []string) error {
	err := s.purgeCatalogVersionAssets(ctx, versionID)
	if errors.Is(err, store.ErrCatalogVersionInUse) {
		logging.FromContext(ctx).Info("catalog version is shared with other active songbooks; preserving shared assets", "category", "privacy", "catalog_version_id", versionID, "user_id", userID)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Error("failed purging catalog version", "category", "privacy", "catalog_version_id", versionID, "user_id", userID, "error", err)
		return s.failCascade(ctx, userID, "purge_catalog_version", "failed to purge catalog version", err, nil)
	}
	if s.Auth != nil {
		if progErr := s.Auth.RecordAccountDeletionProgress(ctx, userID, "purge_catalog_version", "", []string{versionID}); progErr != nil && !errors.Is(progErr, os.ErrNotExist) {
			logging.FromContext(ctx).Error("failed recording deletion progress", "category", "privacy", "user_id", userID, "error", progErr)
			return s.failCascade(ctx, userID, "record_progress", "failed to record account deletion progress", progErr, catalogVersionsToPurge)
		}
	}
	return nil
}

func (s *Service) purgeCatalogVersionAssets(ctx context.Context, versionID string) error {
	return s.Catalogs.PurgeCatalogVersion(ctx, versionID, func(prefix string) error {
		if prefix != "" && s.Assets != nil {
			return s.Assets.DeletePrefix(ctx, prefix)
		}
		return nil
	}, store.PurgeCatalogOptions{
		LeaseDuration:       s.CatalogLeaseDuration,
		ReleaseLeaseOnError: true,
	})
}

func (s *Service) finalizeUserDeletion(ctx context.Context, userID string) error {
	if s.Auth == nil {
		return nil
	}
	var lastFinalizeErr error
	for finalizeAttempt := 0; finalizeAttempt < 4; finalizeAttempt++ {
		err := s.Auth.DeleteUser(ctx, userID)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		lastFinalizeErr = err
		if retryErr := s.purgePendingCatalogVersionsOnRetry(ctx, userID, err); retryErr != nil {
			return retryErr
		}
	}
	logging.FromContext(ctx).Error("failed deleting user record after finalization retry exhaustion", "category", "privacy", "user_id", userID, "error", lastFinalizeErr)
	return s.failCascade(ctx, userID, "delete_user", "failed to delete account after finalization retry exhaustion", lastFinalizeErr, nil)
}

func (s *Service) purgePendingCatalogVersionsOnRetry(ctx context.Context, userID string, deleteErr error) error {
	current, getErr := s.Auth.GetUser(ctx, userID)
	if getErr != nil || current == nil || len(current.PendingCatalogVersions) == 0 {
		logging.FromContext(ctx).Error("failed deleting user record", "category", "privacy", "user_id", userID, "error", deleteErr)
		return s.failCascade(ctx, userID, "delete_user", "failed to delete account", deleteErr, nil)
	}
	for _, versionID := range current.PendingCatalogVersions {
		if err := s.purgePendingVersionDuringFinalize(ctx, userID, versionID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) purgePendingVersionDuringFinalize(ctx context.Context, userID, versionID string) error {
	if s.Catalogs != nil {
		pErr := s.purgeCatalogVersionAssets(ctx, versionID)
		if pErr != nil && !errors.Is(pErr, os.ErrNotExist) && !errors.Is(pErr, store.ErrCatalogVersionInUse) {
			return s.failCascade(ctx, userID, "purge_catalog_version", "failed to purge catalog version", pErr, nil)
		}
	}
	if progErr := s.Auth.RecordAccountDeletionProgress(ctx, userID, "purge_catalog_version", "", []string{versionID}); progErr != nil && !errors.Is(progErr, os.ErrNotExist) {
		return s.failCascade(ctx, userID, "record_progress", "failed to record account deletion progress", progErr, nil)
	}
	return nil
}
