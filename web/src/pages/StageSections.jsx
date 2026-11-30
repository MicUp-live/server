import { BrandIcon } from '../components/BrandIcon'
import { Spinner } from '../components/Spinner'
import { QRCodeDisplay } from '../components/QRCodeDisplay'
import { STAGE_HEADING } from '../components/ui/status.js'
import { formatWaitEstimate } from '../utils/waitTime.js'
import './Stage.css'

const NEXT_COUNT = 3

function formatPitchLabel(keyChange) {
    return keyChange > 0 ? `+${keyChange}♯` : `${keyChange}♭`
}

function queueChipLabel(eventStatus, lineLength) {
    if (eventStatus === 'paused') return 'Requests paused'
    if (eventStatus === 'ended') return 'Show ended'
    if (lineLength > 0) return `${lineLength} in line · ${formatWaitEstimate(lineLength)}`
    return 'Queue Open'
}

export function StageHeader({ event, lineLength, currentTime }) {
    const subtitle = event?.venue_name ? `${event.venue_name} — ${event.name}` : (event?.name || 'Live Stage Monitor')
    return (
        <header class="stage-header">
            <div class="stage-brand">
                <BrandIcon size={36} />
                <div>
                    <div class="stage-wordmark">MicUp<span>.live</span></div>
                    <div class="stage-subtitle">{subtitle}</div>
                </div>
            </div>
            <div class="stage-header-right">
                <span class={`stage-chip stage-chip--${event?.status || 'active'}`} data-testid="stage-queue-chip">
                    {queueChipLabel(event?.status, lineLength)}
                </span>
                <span class="stage-clock" aria-label="Current time">{currentTime}</span>
            </div>
        </header>
    )
}

function SongLine({ singer, size = 'lg' }) {
    return (
        <div class={`stage-song stage-song--${size}`}>
            <div class="stage-song-title" data-testid="stage-current-song">{singer.song_title}</div>
            {singer.song_artist && <div class="stage-song-artist">{singer.song_artist}</div>}
            {singer.key_change !== 0 && singer.key_change !== undefined && singer.key_change !== null && (
                <div class="stage-pitch">Key {formatPitchLabel(singer.key_change)}</div>
            )}
        </div>
    )
}

function StageNow({ current, firstInLine, isShaking }) {
    if (current) {
        return (
            <section class={`stage-now${isShaking ? ' is-updating' : ''}`} data-testid="stage-now" data-state="onstage">
                <div class="stage-label stage-label--accent">{STAGE_HEADING.current}</div>
                <h1 class="stage-name" data-testid="stage-current-singer">{current.singer_name}</h1>
                <SongLine singer={current} />
            </section>
        )
    }
    if (firstInLine) {
        return (
            <section class="stage-now stage-now--idle" data-testid="stage-now" data-state="idle">
                <div class="stage-label">{STAGE_HEADING.idle}</div>
                <h1 class="stage-name stage-name--muted" data-testid="stage-first-in-line">{firstInLine.singer_name}</h1>
                <SongLine singer={firstInLine} size="md" />
            </section>
        )
    }
    return (
        <section class="stage-now stage-now--empty" data-testid="stage-now" data-state="empty">
            <div class="stage-label">{STAGE_HEADING.empty}</div>
            <h1 class="stage-name stage-name--muted">Scan the code to sing</h1>
            <p class="stage-empty-copy">Browse the songbook on your phone, request a song, and watch your spot in line.</p>
        </section>
    )
}

function StageNextList({ heading, items, remaining }) {
    return (
        <section class="stage-next" data-testid="stage-next">
            <div class="stage-label">{heading}</div>
            {items.length === 0 ? (
                <p class="stage-next-empty">No one else in line yet.</p>
            ) : (
                <ol class="stage-next-list">
                    {items.map((item, i) => (
                        <li key={item.id} class={`stage-next-row${i === 0 ? ' is-first' : ''}`} data-testid="stage-next-row">
                            <span class="stage-next-pos">{i + 1}</span>
                            <div class="stage-next-body">
                                <span class="stage-next-name" data-testid="stage-next-name">{item.singer_name}</span>
                                <span class="stage-next-song">
                                    {item.song_title}{item.song_artist ? ` — ${item.song_artist}` : ''}
                                </span>
                            </div>
                            {item.key_change !== 0 && item.key_change !== undefined && item.key_change !== null && (
                                <span class="stage-next-key">{formatPitchLabel(item.key_change)}</span>
                            )}
                        </li>
                    ))}
                </ol>
            )}
            {remaining > 0 && <div class="stage-next-more">+{remaining} more in line</div>}
        </section>
    )
}

/**
 * Two-column TV board. Left: who is on stage (or who is first in line, or an
 * empty prompt). Right: the next singers in order and the join QR code.
 * No click affordances: the TV is not interactive.
 */
export function StageBody({ isLoading, onStage, line, isShaking, joinUrl, joinCode, showQrModal, onToggleEnlarge }) {
    if (isLoading) {
        return (
            <div class="stage-loading">
                <Spinner label="Loading stage..." />
            </div>
        )
    }

    const current = onStage[0] || null
    // Anyone else marked on stage (out-of-order calls) is listed first.
    const upcoming = current ? [...onStage.slice(1), ...line] : line.slice(1)
    const firstInLine = current ? null : (line[0] || null)
    const nextItems = upcoming.slice(0, NEXT_COUNT)
    const remaining = Math.max(0, upcoming.length - NEXT_COUNT)
    const heading = current ? STAGE_HEADING.next : 'AFTER THAT'

    return (
        <main class="stage-grid">
            <StageNow current={current} firstInLine={firstInLine} isShaking={isShaking} />
            <div class="stage-side">
                {(current || firstInLine) && (
                    <StageNextList heading={heading} items={nextItems} remaining={remaining} />
                )}
                <div class={`stage-qr${current || firstInLine ? ' stage-qr--compact' : ''}`} data-testid="stage-qr">
                    <QRCodeDisplay
                        url={joinUrl}
                        joinCode={joinCode}
                        size={current || firstInLine ? 140 : 260}
                        title="Scan to sing"
                        subtitle="Browse and request from your phone"
                        allowEnlarge={false}
                        enlarged={showQrModal}
                        onToggleEnlarge={onToggleEnlarge}
                    />
                </div>
            </div>
        </main>
    )
}

/**
 * Ended show: a clean closing screen. No stage singer, no join QR and no
 * announcement, so nobody scans in or walks up to a closed show.
 */
export function StageEnded({ event }) {
    const where = event?.venue_name || event?.name || ''
    return (
        <main class="stage-ended" data-testid="stage-ended">
            <div class="stage-label">Show ended</div>
            <h1 class="stage-name stage-name--muted">Thanks for singing{where ? ` at ${where}` : ''}.</h1>
            <p class="stage-empty-copy">Requests are closed. See you at the next show.</p>
        </main>
    )
}

export function StageAnnouncementBanner({ announcement }) {
    if (!announcement) return null
    return (
        <div class="stage-announcement" role="status" data-testid="stage-announcement">
            <div class="stage-label stage-label--accent">Host announcement</div>
            <div class="stage-announcement-text">{announcement}</div>
        </div>
    )
}
