import { useId } from 'preact/hooks'
import { ActionPopover } from '../../../components/ui/ActionPopover.jsx'
import { Badge } from '../../../components/ui/Badge.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import { resolveSongbookShowState } from '../hooks/useStartShowHandoff.js'
import { getSongbookPermissions } from '../../../utils/songbookPermissions.js'
import './QueueDialogs.css'

function SongbookEditForm({ editing, saving, onChange, onSubmit, onCancel }) {
    const nameId = useId()
    const slugId = useId()

    return (
        <form
            onSubmit={event => {
                event.preventDefault()
                onSubmit({ name: editing.name, slug: editing.slug })
            }}
            class="kj-sb-edit-form"
        >
            <div class="kj-sb-edit-field">
                <label htmlFor={nameId} class="kj-sb-edit-label">Songbook Name</label>
                <input id={nameId} value={editing.name} onInput={event => onChange({ ...editing, name: event.target.value })} required />
            </div>
            <div class="kj-sb-edit-field">
                <label htmlFor={slugId} class="kj-sb-edit-label">Short Code / Custom Slug (e.g. DAVEMIC)</label>
                <input
                    id={slugId}
                    value={editing.slug || ''}
                    onInput={event => onChange({ ...editing, slug: event.target.value.toLowerCase().replace(/[^a-z0-9_-]/g, '') })}
                    placeholder="optional short code, e.g. davemic"
                />
                <span class="kj-dialog-check-desc">
                    Patrons can join via this code directly on the home page or at /book/{editing.slug || '[code]'}
                </span>
            </div>
            <div class="kj-footer-actions">
                <Button type="submit" variant="primary" size="sm" disabled={saving}>Save Changes</Button>
                <Button type="button" variant="secondary" size="sm" onClick={onCancel}>Cancel</Button>
            </div>
        </form>
    )
}

function SharedBadge({ songbook, perms }) {
    const ownerSuffix = songbook.owner_display_name ? ` by ${songbook.owner_display_name}` : ''
    const roles = [perms.canEditCatalog && 'Edit', perms.canHostShows && 'Host'].filter(Boolean).join(' + ')

    return (
        <Badge>
            Shared{ownerSuffix}
            {' · '}
            {roles}
        </Badge>
    )
}

function SongbookBadges({ songbook, perms }) {
    return (
        <div class="kj-sb-badges">
            <strong class="kj-sb-title">{songbook.name}</strong>
            {songbook.slug && (
                <span class="kj-sb-code-pill">
                    <span>CODE:</span> {songbook.slug.toUpperCase()}
                </span>
            )}
            {songbook.is_public ? (
                <span class="kj-sb-visibility is-public">● Public</span>
            ) : (
                <span class="kj-sb-visibility">○ Private</span>
            )}
            {!perms.isOwner && <SharedBadge songbook={songbook} perms={perms} />}
        </div>
    )
}

function LiveEventBadge({ liveEvent }) {
    if (!liveEvent) return null
    const label = liveEvent.venue_name || liveEvent.name

    return (
        <div class="kj-sb-live-pill">
            <span class="kj-sb-live-dot" aria-hidden="true"></span>
            <span>Live in: {label} ({liveEvent.join_code})</span>
        </div>
    )
}

function SongbookShowAction({ canHostShows, showState, eventsLoading, onRetry, onStartShow }) {
    if (!canHostShows && showState.status !== 'live') return null

    if (showState.status === 'error') {
        return (
            <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={onRetry}
                disabled={eventsLoading}
                title="Failed to check show status. Click to retry."
            >
                <Icon name="alert" size={14} />
                <span>Retry Show Check</span>
            </Button>
        )
    }

    if (showState.status === 'loading') {
        return (
            <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled
            >
                <Icon name="clock" size={14} />
                <span>Checking Shows...</span>
            </Button>
        )
    }

    if (showState.status === 'live') {
        return (
            <Button
                variant="primary"
                size="sm"
                href={showState.queueUrl}
            >
                <Icon name="mic" size={14} />
                <span>Live Show Queue</span>
            </Button>
        )
    }

    return (
        <Button
            type="button"
            variant="primary"
            size="sm"
            onClick={onStartShow}
        >
            <Icon name="mic" size={14} />
            <span>Start Show</span>
        </Button>
    )
}

function CatalogMenuItems({ isExporting, close, onAssistant, onExportCSV }) {
    return (
        <>
            <button
                type="button"
                class="kj-action-item kj-mobile-only"
                onClick={() => { close(); onAssistant() }}
            >
                <Icon name="upload" size={14} />
                <span>Assistant Sync</span>
            </button>
            <button
                type="button"
                class="kj-action-item"
                onClick={() => { close(); onExportCSV() }}
                disabled={isExporting}
            >
                <Icon name={isExporting ? 'clock' : 'download'} size={14} />
                <span>{isExporting ? 'Exporting CSV...' : 'Export CSV'}</span>
            </button>
        </>
    )
}

function PublicMenuItems({ songbook, close, onCopyLink, onQr }) {
    return (
        <>
            <button
                type="button"
                class="kj-action-item"
                onClick={() => { onCopyLink(); close() }}
            >
                <Icon name="link" size={14} />
                <span>Copy Share Link</span>
            </button>
            <button
                type="button"
                class="kj-action-item"
                onClick={() => { close(); onQr() }}
            >
                <Icon name="qr" size={14} />
                <span>Download QR Code</span>
            </button>
            <a
                class="kj-action-item"
                href={`/book/${songbook.slug || songbook.public_id}`}
                target="_blank"
                rel="noopener noreferrer"
                onClick={close}
            >
                <Icon name="eye" size={14} />
                <span>Preview Public Book</span>
            </a>
        </>
    )
}

function ManageMenuItems({ songbook, hasLinkedEvents, close, onTogglePublic, onEdit, onDelete }) {
    return (
        <>
            <button
                type="button"
                class="kj-action-item"
                onClick={() => { close(); onTogglePublic() }}
            >
                <Icon name={songbook.is_public ? 'lock' : 'globe'} size={14} />
                <span>{songbook.is_public ? 'Make Private' : 'Publish Songbook'}</span>
            </button>
            <button
                type="button"
                class="kj-action-item"
                onClick={() => { close(); onEdit() }}
            >
                <Icon name="edit" size={14} />
                <span>Edit Details</span>
            </button>
            <hr class="kj-action-divider" />
            <button
                type="button"
                class="kj-action-item kj-action-item-danger"
                onClick={() => { close(); onDelete() }}
                title={hasLinkedEvents ? 'Cannot delete while linked to events' : 'Delete songbook'}
            >
                <Icon name="trash" size={14} />
                <span>Delete Songbook</span>
            </button>
        </>
    )
}

function SongbookMoreMenu({
    songbook,
    perms,
    exportingId,
    hasLinkedEvents,
    onAssistant,
    onExportCSV,
    onCopyLink,
    onQr,
    onTogglePublic,
    onEdit,
    onDelete,
}) {
    const canShowMenu = perms.canEditCatalog || perms.canManageBook || songbook.is_public
    if (!canShowMenu) return null

    return (
        <ActionPopover
            label={`More actions for ${songbook.name}`}
            panelTitle={songbook.name}
            triggerText="⋯ More"
        >
            {(close) => (
                <>
                    {perms.canEditCatalog && (
                        <CatalogMenuItems
                            isExporting={exportingId === songbook.id}
                            close={close}
                            onAssistant={onAssistant}
                            onExportCSV={onExportCSV}
                        />
                    )}
                    {songbook.is_public && songbook.public_id && (
                        <PublicMenuItems
                            songbook={songbook}
                            close={close}
                            onCopyLink={onCopyLink}
                            onQr={onQr}
                        />
                    )}
                    {perms.canManageBook && (
                        <ManageMenuItems
                            songbook={songbook}
                            hasLinkedEvents={hasLinkedEvents}
                            close={close}
                            onTogglePublic={onTogglePublic}
                            onEdit={onEdit}
                            onDelete={onDelete}
                        />
                    )}
                </>
            )}
        </ActionPopover>
    )
}

export function SongbookCard({
    songbook,
    events,
    eventsLoading,
    eventsError,
    editing,
    saving,
    exportingId,
    onEditChange,
    onUpdate,
    onCancelEdit,
    onStartEdit,
    onRetryEvents,
    onStartShow,
    onManageSongs,
    onAssistant,
    onManageAccess,
    onExportCSV,
    onCopyLink,
    onQr,
    onDelete,
}) {
    const perms = getSongbookPermissions(songbook)
    const showState = resolveSongbookShowState(songbook.id, events, { eventsLoading, eventsError })
    const { hasLiveShow, liveEvent } = showState

    if (editing?.id === songbook.id) {
        return (
            <div class="card kj-songbook-card">
                <SongbookEditForm
                    editing={editing}
                    saving={saving}
                    onChange={onEditChange}
                    onSubmit={patch => onUpdate(songbook, patch)}
                    onCancel={onCancelEdit}
                />
            </div>
        )
    }

    const songCountLabel = songbook.song_count === 1 ? 'song' : 'songs'
    const hasLinkedEvents = events.some(e => e.songbook_id === songbook.id)

    return (
        <div class="card kj-songbook-card">
            <div class="kj-sb-card-head">
                <div>
                    <SongbookBadges songbook={songbook} perms={perms} />
                    <div class="kj-sb-count">
                        {songbook.song_count} {songCountLabel}
                    </div>
                    {hasLiveShow && <LiveEventBadge liveEvent={liveEvent} />}
                </div>
            </div>

            <div class="kj-songbook-actions">
                <SongbookShowAction
                    canHostShows={perms.canHostShows}
                    showState={showState}
                    eventsLoading={eventsLoading}
                    onRetry={onRetryEvents}
                    onStartShow={() => onStartShow(songbook.id)}
                />

                {perms.canEditCatalog && (
                    <>
                        <Button type="button" variant="secondary" size="sm" onClick={() => onManageSongs(songbook)}>
                            <Icon name="music" size={14} />
                            Manage Songs
                        </Button>
                        <Button type="button" variant="secondary" size="sm" class="kj-desktop-only" onClick={() => onAssistant(songbook)}>
                            <Icon name="upload" size={14} />
                            Assistant Sync
                        </Button>
                    </>
                )}

                {perms.canManageAccess && (
                    <Button type="button" variant="secondary" size="sm" onClick={() => onManageAccess(songbook)}>
                        <Icon name="users" size={14} />
                        Manage Access
                    </Button>
                )}

                <SongbookMoreMenu
                    songbook={songbook}
                    perms={perms}
                    exportingId={exportingId}
                    hasLinkedEvents={hasLinkedEvents}
                    onAssistant={() => onAssistant(songbook)}
                    onExportCSV={() => onExportCSV(songbook)}
                    onCopyLink={() => onCopyLink(songbook)}
                    onQr={() => onQr(songbook)}
                    onTogglePublic={() => onUpdate(songbook, { is_public: !songbook.is_public })}
                    onEdit={() => onStartEdit({ id: songbook.id, name: songbook.name, slug: songbook.slug || '' })}
                    onDelete={() => onDelete(songbook)}
                />
            </div>
        </div>
    )
}
