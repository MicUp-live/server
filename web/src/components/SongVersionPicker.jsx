import { useState, useEffect, useMemo } from 'preact/hooks'
import { describeVersion, formatVersionLabel } from '../pages/singer/utils/groupSongVersions.js'
import { Icon } from './ui/Icon.jsx'
import './SingerDialogs.css'

/**
 * Progressive-disclosure backing-track picker for multi-version songs.
 * Defaults to "Host's Choice" (empty string) for zero-friction requests.
 */
export function SongVersionPicker({ versions = [], selectedVersionId = '', onSelectVersionId }) {
    const [expanded, setExpanded] = useState(false)

    useEffect(() => {
        setExpanded(false)
    }, [versions])

    const described = useMemo(() => {
        if (!Array.isArray(versions) || versions.length <= 1) return []
        return versions.map((v, idx) => ({
            version: v,
            id: v.song_id || v.id || '',
            info: describeVersion(v, idx, versions),
        }))
    }, [versions])

    if (described.length <= 1) {
        return null
    }

    const selectedEntry = selectedVersionId
        ? described.find(entry => entry.id === selectedVersionId)
        : null
    const selectedSummary = selectedEntry
        ? formatVersionLabel(selectedEntry.version, described.indexOf(selectedEntry), versions)
        : ''
    const hasAnyMetadata = described.some(entry => entry.info.hasMetadata)

    return (
        <div>
            <button
                type="button"
                class="singer-version-toggle"
                onClick={() => setExpanded(prev => !prev)}
                aria-expanded={expanded}
            >
                <Icon name={expanded ? 'chevronDown' : 'chevronRight'} size={14} />
                <span>
                    {selectedSummary
                        ? `Version: ${selectedSummary} (${versions.length} available)`
                        : `Select specific version (${versions.length} available)`}
                </span>
            </button>

            {expanded && (
                <div class="singer-version-list">
                    <label
                        htmlFor="song-version-host-choice"
                        class={`singer-version-option${!selectedVersionId ? ' is-selected' : ''}`}
                    >
                        <input
                            id="song-version-host-choice"
                            type="radio"
                            name="song-version-choice"
                            class="singer-version-option__radio"
                            value=""
                            checked={!selectedVersionId}
                            onChange={() => onSelectVersionId('')}
                        />
                        <span class="singer-version-option__copy">
                            <span class="singer-version-option__label">Host's Choice / Best Available</span>
                            <span class="singer-version-option__desc">
                                Let the host pick the best backing track
                            </span>
                        </span>
                    </label>

                    {described.map(({ id: vId, info }, idx) => {
                        const isSelected = Boolean(selectedVersionId) && selectedVersionId === vId
                        const showDiscPill = Boolean(info.disc && info.disc !== info.label)
                        const radioId = `song-version-option-${idx}`
                        return (
                            <label
                                key={vId || idx}
                                htmlFor={radioId}
                                class={`singer-version-option${isSelected ? ' is-selected' : ''}`}
                            >
                                <input
                                    id={radioId}
                                    type="radio"
                                    name="song-version-choice"
                                    class="singer-version-option__radio"
                                    value={vId}
                                    checked={isSelected}
                                    onChange={() => onSelectVersionId(vId)}
                                />
                                <div class="singer-version-option__copy">
                                    <div class="singer-version-option__row">
                                        <span class="singer-version-option__label">
                                            {info.label}
                                        </span>
                                        {showDiscPill && (
                                            <span class="singer-version-disc">
                                                {info.disc}
                                            </span>
                                        )}
                                    </div>
                                    {info.details.length > 0 && (
                                        <div class="singer-version-details">
                                            {info.details.map((detail, detailIdx) => (
                                                <span key={detailIdx} class="singer-version-detail-chip">
                                                    {detail}
                                                </span>
                                            ))}
                                        </div>
                                    )}
                                </div>
                            </label>
                        )
                    })}

                    {!hasAnyMetadata && (
                        <div class="singer-version-empty">
                            No publisher or version details were provided in this host's catalog.
                        </div>
                    )}
                </div>
            )}
        </div>
    )
}
