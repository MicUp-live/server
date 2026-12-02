import { useId } from 'preact/hooks'
import { countLabel } from '../../../utils/plural.js'
import { filterHostableSongbooks } from '../../../utils/songbookPermissions.js'
import { Icon } from '../../../components/ui/index.js'
import './QueueDialogs.css'

export function generateRandomJoinCode(prefix = '') {
    const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'
    let code = prefix ? prefix.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 4) : ''
    while (code.length < 6) {
        code += chars.charAt(Math.floor(Math.random() * chars.length))
    }
    return code
}

export function ShowDetailsSection({
    currentEvent,
    songbooks = [],
    settingsForm,
    setSettingsForm,
    nameError = '',
    joinCodeError = '',
    onNameInput,
    onNameBlur,
    onJoinCodeInput,
    onJoinCodeBlur,
    titleInputRef,
    joinCodeInputRef,
}) {
    const venueId = useId()
    const titleId = useId()
    const nameErrorId = useId()
    const joinCodeId = useId()
    const joinCodeHintId = useId()
    const joinCodeErrorId = useId()
    const songbookSelectId = useId()

    const hostableSongbooks = filterHostableSongbooks(songbooks)
    const currentSongbookId = currentEvent.songbook_id || ''
    const currentInHostable = Boolean(currentSongbookId && hostableSongbooks.some(sb => sb.id === currentSongbookId))
    const matchedCurrentBook = currentSongbookId ? songbooks.find(sb => sb.id === currentSongbookId) : null
    const showSongbookField = songbooks.length > 0 || Boolean(currentSongbookId) || Boolean(currentEvent.detached_songbook_name)

    const selectedHostable = hostableSongbooks.find(sb => sb.id === settingsForm.songbook_id)
    const isSelectedUnpublished = selectedHostable && (
        (selectedHostable.song_count || 0) === 0 ||
        (!selectedHostable.catalog_version_id && !selectedHostable.catalog_version && !selectedHostable.static_ready)
    )

    const requireJoinCode = Boolean(currentEvent.join_code)
    const joinCodeDescribedBy = joinCodeError ? `${joinCodeHintId} ${joinCodeErrorId}` : joinCodeHintId

    return (
        <div class="kj-dialog-panel">
            <div class="kj-dialog-panel__title">
                <Icon name="edit" size={16} />
                Show Details
            </div>
            <div class="kj-dialog-panel__sub">
                Venue, show title, singer join code, and songbook library.
            </div>

            <div class="kj-dialog-stack kj-dialog-stack--sm">
                <div>
                    <label htmlFor={venueId} class="kj-dialog-label">
                        Venue Name <span class="kj-dialog-optional">(optional)</span>
                    </label>
                    <input
                        id={venueId}
                        name="venue_name"
                        type="text"
                        class="kj-dialog-input kj-dialog-input--surface"
                        placeholder="e.g. O'Malley's Irish Pub"
                        value={settingsForm.venue_name}
                        enterKeyHint="next"
                        onInput={e => setSettingsForm(prev => ({ ...prev, venue_name: e.currentTarget.value }))}
                    />
                </div>

                <div>
                    <label htmlFor={titleId} class="kj-dialog-label">
                        Show / Event Title <span class="kj-dialog-required" aria-hidden="true">*</span>
                    </label>
                    <input
                        ref={titleInputRef}
                        id={titleId}
                        name="name"
                        type="text"
                        class={`kj-dialog-input kj-dialog-input--surface${nameError ? ' has-error' : ''}`}
                        placeholder="e.g. Tuesday Night Live"
                        value={settingsForm.name}
                        required
                        enterKeyHint="next"
                        aria-invalid={nameError ? 'true' : 'false'}
                        aria-describedby={nameError ? nameErrorId : undefined}
                        onInput={e => onNameInput(e.currentTarget.value)}
                        onBlur={e => onNameBlur(e.currentTarget.value)}
                    />
                    {nameError && (
                        <div id={nameErrorId} class="kj-dialog-error">
                            {nameError}
                        </div>
                    )}
                </div>

                <div>
                    <div class="kj-dialog-label-row">
                        <label htmlFor={joinCodeId} class="kj-dialog-label">
                            Singer Join Code {requireJoinCode && <span class="kj-dialog-required" aria-hidden="true">*</span>}
                        </label>
                        <button
                            type="button"
                            class="kj-dialog-link-btn"
                            onClick={() => onJoinCodeInput(generateRandomJoinCode(settingsForm.venue_name))}
                        >
                            <Icon name="shuffle" size={13} />
                            Random Code
                        </button>
                    </div>
                    <input
                        ref={joinCodeInputRef}
                        id={joinCodeId}
                        name="join_code"
                        type="text"
                        class={`kj-dialog-input kj-dialog-input--surface kj-dialog-input--mono${joinCodeError ? ' has-error' : ''}`}
                        placeholder="e.g. OMALLEY"
                        value={settingsForm.join_code}
                        required={requireJoinCode}
                        minLength={1}
                        maxLength={16}
                        pattern="[A-Z0-9]{1,16}"
                        autoCorrect="off"
                        autoCapitalize="none"
                        spellCheck={false}
                        autoComplete="off"
                        enterKeyHint="next"
                        aria-invalid={joinCodeError ? 'true' : 'false'}
                        aria-describedby={joinCodeDescribedBy}
                        onInput={e => onJoinCodeInput(e.currentTarget.value)}
                        onBlur={e => onJoinCodeBlur(e.currentTarget.value)}
                    />
                    <div id={joinCodeHintId} class="kj-dialog-hint">
                        Singers enter this code at <code>micup.live</code> (1–16 letters or numbers). Changing it updates the join link and Stage TV QR code.
                    </div>
                    {joinCodeError && (
                        <div id={joinCodeErrorId} class="kj-dialog-error">
                            {joinCodeError}
                        </div>
                    )}
                </div>

                {showSongbookField && (
                    <div>
                        <label htmlFor={songbookSelectId} class="kj-dialog-label">
                            Master Songbook Library <span class="kj-dialog-required" aria-hidden="true">*</span>
                        </label>
                        <select
                            id={songbookSelectId}
                            name="songbook_id"
                            class="kj-dialog-input kj-dialog-input--surface"
                            value={settingsForm.songbook_id}
                            onChange={e => setSettingsForm(prev => ({ ...prev, songbook_id: e.currentTarget.value }))}
                        >
                            {!currentSongbookId && (
                                <option value="">
                                    {currentEvent.detached_songbook_name
                                        ? `Detached (${currentEvent.detached_songbook_name} removed)`
                                        : 'Detached — select a songbook'}
                                </option>
                            )}
                            {currentSongbookId && !currentInHostable && (
                                <option value={currentSongbookId}>
                                    {matchedCurrentBook ? `${matchedCurrentBook.name} (current)` : 'Current Songbook (current)'}
                                </option>
                            )}
                            {hostableSongbooks.map(sb => (
                                <option key={sb.id} value={sb.id}>
                                    {sb.name} ({countLabel(sb.song_count || 0, 'song')})
                                </option>
                            ))}
                        </select>
                        {isSelectedUnpublished && (
                            <div class="kj-dialog-warn">
                                <Icon name="alert" size={16} />
                                <div>
                                    <strong>No published catalog:</strong> This songbook has no songs or published static catalog yet. Remember to import and publish songs before singers join!
                                </div>
                            </div>
                        )}
                    </div>
                )}
            </div>
        </div>
    )
}
