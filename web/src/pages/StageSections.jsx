import { BrandIcon } from '../components/BrandIcon'
import { SparkleSymbol, MusicNoteSymbol } from '../components/EmotionSymbols'
import { Spinner } from '../components/Spinner'
import { QRCodeDisplay } from '../components/QRCodeDisplay'
import { formatWaitEstimate } from '../utils/waitTime.js'

function formatPitchLabel(keyChange) {
    return keyChange > 0 ? `+${keyChange}♯` : `${keyChange}♭`
}

export function StageStyles() {
    return (
        <style>{`
            @keyframes stageShiftShake {
                0% { transform: translate(0, 0) rotate(0deg); }
                15% { transform: translate(-6px, 3px) rotate(-0.5deg); }
                30% { transform: translate(6px, -3px) rotate(0.5deg); }
                45% { transform: translate(-4px, 2px) rotate(-0.3deg); }
                60% { transform: translate(4px, -2px) rotate(0.3deg); }
                75% { transform: translate(-2px, 1px) rotate(0deg); }
                100% { transform: translate(0, 0) rotate(0deg); }
            }
            @keyframes stageBadgePop {
                0% { transform: scale(0.6); opacity: 0; }
                60% { transform: scale(1.1); opacity: 1; }
                100% { transform: scale(1); opacity: 1; }
            }
            @media (max-height: 780px) {
                .stage-view { padding: var(--space-3) var(--space-6) !important; }
                .stage-header { margin-bottom: var(--space-3) !important; padding-bottom: var(--space-2) !important; }
                .stage-grid { gap: var(--space-4) !important; }
                .stage-right-col { gap: var(--space-3) !important; }
                .stage-up-next-card { padding: var(--space-3) var(--space-4) !important; }
                .stage-side-qr { padding: var(--space-3) var(--space-4) !important; }
            }
        `}</style>
    )
}

export function StageHeader({ event, isShaking, queueLength, currentTime, onShowQr, onToggleFullscreen }) {
    const subtitle = event?.venue_name ? `${event.venue_name} — ${event.name}` : 'Live Stage Monitor'
    const queueLabel = queueLength > 0 ? `${queueLength} in line • ${formatWaitEstimate(queueLength)}` : 'Queue Open'

    return (
        <header class="stage-header" style={{
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            borderBottom: 'var(--border-width) solid var(--color-border)',
            paddingBottom: 'var(--space-4)',
            marginBottom: 'var(--space-8)',
        }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 'var(--space-3)' }}>
                <BrandIcon size={36} />
                <div>
                    <div style={{ fontSize: 'var(--text-xl)', fontWeight: 'var(--font-bold)', fontFamily: 'var(--font-display)', letterSpacing: '-0.02em' }}>
                        MicUp<span style={{ color: 'var(--color-accent)' }}>.live</span>
                    </div>
                    <div style={{ fontSize: 'var(--text-sm)', color: 'var(--color-text-dim)' }}>
                        {subtitle}
                    </div>
                </div>
            </div>

            <div style={{ display: 'flex', alignItems: 'center', gap: 'var(--space-6)' }}>
                {isShaking && (
                    <div style={{
                        background: 'var(--color-accent)',
                        color: 'var(--color-on-accent)',
                        border: 'var(--border-width) solid var(--color-ink-dark)',
                        padding: '6px 14px',
                        borderRadius: 'var(--radius-full)',
                        fontSize: 'var(--text-sm)',
                        fontWeight: 'var(--font-bold)',
                        letterSpacing: '0.06em',
                        textTransform: 'uppercase',
                        boxShadow: 'var(--shadow-sticker-sm)',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '6px',
                        animation: 'stageBadgePop 0.3s ease-out',
                    }}>
                        <span aria-hidden="true">⚡</span>
                        <span>ROTATION UPDATE</span>
                    </div>
                )}
                <div style={{
                    display: 'inline-flex',
                    alignItems: 'center',
                    gap: '6px',
                    padding: '6px 14px',
                    borderRadius: 'var(--radius-full)',
                    background: 'var(--color-accent-tint)',
                    border: 'var(--border-width) solid var(--color-accent)',
                    color: 'var(--color-text-bright)',
                    fontSize: 'var(--text-sm)',
                    fontWeight: 'var(--font-bold)',
                    letterSpacing: '0.06em',
                    textTransform: 'uppercase',
                }}>
                    <span style={{ width: '8px', height: '8px', borderRadius: '50%', background: 'var(--color-accent)' }}></span>
                    <span>{queueLabel}</span>
                </div>
                <div style={{
                    fontSize: 'var(--text-3xl)',
                    fontFamily: 'var(--font-mono)',
                    fontWeight: 'var(--font-bold)',
                    color: 'var(--genre-accent)',
                }}>
                    {currentTime}
                </div>
                <button
                    type="button"
                    onClick={onShowQr}
                    class="btn btn-secondary btn-sm"
                    title="Enlarge QR Code for the Room"
                    style={{ fontSize: '1rem', padding: '6px 14px', display: 'inline-flex', alignItems: 'center', gap: '6px' }}
                >
                    <span aria-hidden="true">📱</span>
                    <span>Show QR</span>
                </button>
                <button
                    type="button"
                    onClick={onToggleFullscreen}
                    class="btn btn-secondary btn-sm"
                    title="Toggle Fullscreen"
                    style={{ fontSize: '1rem', padding: '6px 12px' }}
                >
                    Fullscreen
                </button>
            </div>
        </header>
    )
}

function NowSingingContent({ currentSinger }) {
    return (
        <div>
            <h1 style={{
                margin: '0 0 var(--space-3)',
                fontSize: 'clamp(2.75rem, 4.5vw, 4rem)',
                fontFamily: 'var(--font-display)',
                fontWeight: '800',
                color: 'var(--color-text-bright)',
                lineHeight: 1.05,
                letterSpacing: '-0.02em',
            }}>
                {currentSinger.singer_name}
            </h1>
            <div style={{
                fontFamily: 'var(--font-display)',
                fontSize: 'clamp(1.5rem, 2.4vw, 2.15rem)',
                color: 'var(--genre-accent)',
                fontWeight: 'var(--font-bold)',
                marginTop: 'var(--space-2)',
                borderLeft: '4px solid var(--genre-accent)',
                paddingLeft: 'var(--space-3)',
            }}>
                {currentSinger.song_title}
            </div>
            {currentSinger.song_artist && (
                <div style={{ fontSize: 'var(--text-lg)', color: 'var(--color-text-muted)', marginTop: 'var(--space-2)', paddingLeft: 'calc(4px + var(--space-3))' }}>
                    {currentSinger.song_artist}
                </div>
            )}

            {currentSinger.key_change !== 0 && (
                <div style={{
                    display: 'inline-flex',
                    alignItems: 'center',
                    gap: '6px',
                    marginTop: 'var(--space-4)',
                    background: 'var(--genre-accent-tint)',
                    color: 'var(--genre-accent)',
                    border: 'var(--border-width) solid var(--genre-accent-border)',
                    padding: '4px 14px',
                    borderRadius: 'var(--radius-full)',
                    fontSize: 'var(--text-sm)',
                    fontFamily: 'var(--font-mono)',
                    fontWeight: 'var(--font-bold)',
                }}>
                    <span>Pitch:</span>
                    <span>{formatPitchLabel(currentSinger.key_change)}</span>
                </div>
            )}
        </div>
    )
}

function StageOpenContent({ joinUrl, joinCode, showQrModal, onToggleEnlarge }) {
    return (
        <div style={{
            display: 'flex',
            alignItems: 'center',
            gap: 'var(--space-6)',
            padding: 'var(--space-4) 0',
            flexWrap: 'wrap',
        }}>
            <div style={{ flex: '1 1 240px' }}>
                <h2 style={{
                    margin: '0 0 var(--space-2)',
                    fontSize: 'clamp(2.2rem, 3.6vw, 3rem)',
                    fontFamily: 'var(--font-display)',
                    fontWeight: '800',
                    color: 'var(--color-text-bright)',
                    lineHeight: 1.1,
                    letterSpacing: '-0.02em',
                }}>
                    Queue Open
                </h2>
                <div style={{
                    fontSize: 'var(--text-lg)',
                    color: 'var(--genre-accent)',
                    fontWeight: 'var(--font-semibold)',
                    marginBottom: 'var(--space-3)',
                }}>
                    Scan to browse the songbook and request a song.
                </div>
                <div style={{ color: 'var(--color-text-muted)', fontSize: 'var(--text-sm)' }}>
                    Point your phone camera at the QR code to get in the lineup.
                </div>
            </div>
            <div style={{ flexShrink: 0 }}>
                <QRCodeDisplay
                    url={joinUrl}
                    size={240}
                    showLogo={true}
                    showCode={true}
                    joinCode={joinCode}
                    title="Scan To Sing"
                    subtitle=""
                    allowEnlarge={true}
                    enlarged={showQrModal}
                    onToggleEnlarge={onToggleEnlarge}
                />
            </div>
        </div>
    )
}

function StageNowSingingCard({ currentSinger, isShaking, joinUrl, joinCode, showQrModal, onToggleEnlarge }) {
    return (
        <div style={{
            background: 'var(--color-surface)',
            border: 'var(--border-width) solid var(--color-accent)',
            borderRadius: 'var(--radius-card)',
            padding: 'var(--space-8)',
            boxShadow: 'var(--shadow-sticker-accent)',
            position: 'relative',
            overflow: 'hidden',
            animation: isShaking ? 'stageShiftShake 0.7s cubic-bezier(.36,.07,.19,.97) both' : 'none',
        }}>
            {!isShaking && (
                <div
                    aria-hidden="true"
                    style={{
                        position: 'absolute',
                        top: 'var(--space-5)',
                        right: 'var(--space-5)',
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 'var(--space-2)',
                        pointerEvents: 'none',
                    }}
                >
                    <MusicNoteSymbol size={24} />
                    <SparkleSymbol size={26} />
                </div>
            )}
            {isShaking && (
                <div style={{
                    position: 'absolute',
                    top: 'var(--space-4)',
                    right: 'var(--space-4)',
                    background: 'var(--color-accent)',
                    color: 'var(--color-on-accent)',
                    border: 'var(--border-width) solid var(--color-ink-dark)',
                    padding: '6px 14px',
                    borderRadius: 'var(--radius-full)',
                    fontSize: 'var(--text-xs)',
                    fontWeight: '900',
                    letterSpacing: '0.1em',
                    textTransform: 'uppercase',
                    boxShadow: 'var(--shadow-sticker-sm)',
                    display: 'flex',
                    alignItems: 'center',
                    gap: '6px',
                    animation: 'stageBadgePop 0.4s ease-out',
                    zIndex: 10,
                }}>
                    <span aria-hidden="true">⚡</span>
                    <span>STAGE SHIFT</span>
                </div>
            )}
            <div style={{
                fontSize: 'var(--text-sm)',
                fontFamily: 'var(--font-display)',
                fontWeight: 'var(--font-bold)',
                color: currentSinger ? 'var(--color-accent)' : 'var(--genre-accent)',
                textTransform: 'uppercase',
                letterSpacing: '0.12em',
                display: 'flex',
                alignItems: 'center',
                gap: 'var(--space-2)',
                marginBottom: 'var(--space-4)',
            }}>
                <span style={{ width: '10px', height: '10px', borderRadius: '50%', background: currentSinger ? 'var(--color-accent)' : 'var(--genre-accent)', display: 'inline-block' }}></span>
                <span>{currentSinger ? 'NOW SINGING' : 'WAITING FOR SINGERS'}</span>
            </div>

            {currentSinger ? (
                <NowSingingContent currentSinger={currentSinger} />
            ) : (
                <StageOpenContent
                    joinUrl={joinUrl}
                    joinCode={joinCode}
                    showQrModal={showQrModal}
                    onToggleEnlarge={onToggleEnlarge}
                />
            )}
        </div>
    )
}

function StageOnDeckCard({ singer }) {
    if (!singer) return null
    const artistSuffix = singer.song_artist ? `— ${singer.song_artist}` : ''

    return (
        <div style={{
            background: 'var(--color-surface)',
            border: 'var(--border-width) solid var(--genre-accent)',
            borderRadius: 'var(--radius-card)',
            padding: 'var(--space-6)',
            boxShadow: 'var(--shadow-sticker-genre)',
        }}>
            <div style={{
                fontSize: 'var(--text-xs)',
                fontFamily: 'var(--font-display)',
                fontWeight: 'var(--font-bold)',
                color: 'var(--genre-accent)',
                textTransform: 'uppercase',
                letterSpacing: '0.1em',
                marginBottom: 'var(--space-2)',
            }}>
                UP NEXT
            </div>
            <div style={{
                fontFamily: 'var(--font-display)',
                fontSize: 'var(--text-3xl)',
                fontWeight: '800',
                color: 'var(--color-text-bright)',
                lineHeight: 1.15,
            }}>
                {singer.singer_name}
            </div>
            <div style={{ fontSize: 'var(--text-base)', color: 'var(--color-text-muted)', marginTop: '4px' }}>
                {singer.song_title} {artistSuffix}
            </div>
        </div>
    )
}

function StageRotationList({ upcomingQueue }) {
    return (
        <div class="stage-up-next-card" style={{
            background: 'var(--color-surface)',
            border: 'var(--border-width) solid var(--color-border-strong)',
            borderRadius: 'var(--radius-card)',
            padding: 'var(--space-6)',
            boxShadow: 'var(--shadow-sticker)',
        }}>
            <div style={{
                fontSize: 'var(--text-sm)',
                fontFamily: 'var(--font-display)',
                fontWeight: 'var(--font-bold)',
                color: 'var(--color-text-muted)',
                textTransform: 'uppercase',
                letterSpacing: '0.08em',
                marginBottom: 'var(--space-4)',
            }}>
                Up Next in Rotation
            </div>

            {upcomingQueue.length <= 1 ? (
                <div style={{ color: 'var(--color-text-dim)', fontSize: 'var(--text-sm)', padding: 'var(--space-4) 0' }}>
                    No other singers in line yet.
                </div>
            ) : (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 'var(--space-3)' }}>
                    {upcomingQueue.slice(1, 6).map((item, idx) => (
                        <div
                            key={item.id}
                            style={{
                                display: 'flex',
                                alignItems: 'center',
                                gap: 'var(--space-3)',
                                padding: 'var(--space-3)',
                                background: 'var(--color-surface-alt)',
                                borderRadius: 'var(--radius-card)',
                                border: 'var(--border-width) solid var(--color-border)',
                                borderLeft: '4px solid var(--genre-accent)',
                            }}
                        >
                            <div style={{
                                width: '28px',
                                height: '28px',
                                borderRadius: '50%',
                                background: 'var(--color-surface)',
                                border: 'var(--border-width) solid var(--color-border-strong)',
                                color: 'var(--color-text-muted)',
                                fontFamily: 'var(--font-mono)',
                                fontWeight: 'bold',
                                fontSize: 'var(--text-xs)',
                                display: 'flex',
                                alignItems: 'center',
                                justifyContent: 'center',
                                flexShrink: 0,
                            }}>
                                {idx + 3}
                            </div>
                            <div style={{ flex: 1, minWidth: 0 }}>
                                <div style={{ fontWeight: 'var(--font-bold)', color: 'var(--color-text)', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                                    {item.singer_name}
                                </div>
                                <div style={{ fontSize: 'var(--text-xs)', color: 'var(--color-text-dim)', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                                    {item.song_title}
                                </div>
                            </div>
                        </div>
                    ))}
                </div>
            )}
        </div>
    )
}

function StageSideQrCard({ visible, joinUrl, joinCode, showQrModal, onToggleEnlarge }) {
    if (!visible) return null

    return (
        <div class="stage-side-qr" style={{
            background: 'var(--color-surface)',
            border: 'var(--border-width) solid var(--genre-accent-border)',
            borderRadius: 'var(--radius-card)',
            padding: 'var(--space-6)',
            display: 'flex',
            flexDirection: 'column',
            alignItems: 'center',
            textAlign: 'center',
            boxShadow: 'var(--shadow-sticker-genre)',
        }}>
            <QRCodeDisplay
                url={joinUrl}
                size={240}
                showLogo={true}
                showCode={true}
                joinCode={joinCode}
                title="Scan To Sing"
                subtitle="Point camera to browse & request songs from your phone"
                allowEnlarge={true}
                enlarged={showQrModal}
                onToggleEnlarge={onToggleEnlarge}
            />
        </div>
    )
}

export function StageBody({
    isLoading,
    currentSinger,
    upcomingQueue,
    isShaking,
    joinUrl,
    joinCode,
    showQrModal,
    onToggleEnlarge,
}) {
    if (isLoading) {
        return (
            <div style={{ flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Spinner size="lg" label="Connecting to stage queue..." />
            </div>
        )
    }

    return (
        <div class="stage-grid" style={{
            flex: 1,
            display: 'grid',
            gridTemplateColumns: '1.2fr 0.8fr',
            gap: 'var(--space-8)',
            alignItems: 'start',
        }}>
            {/* Left Hero Column: On Stage & On Deck */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: 'var(--space-6)' }}>
                <StageNowSingingCard
                    currentSinger={currentSinger}
                    isShaking={isShaking}
                    joinUrl={joinUrl}
                    joinCode={joinCode}
                    showQrModal={showQrModal}
                    onToggleEnlarge={onToggleEnlarge}
                />
                <StageOnDeckCard singer={upcomingQueue[0]} />
            </div>

            {/* Right Column: Rotation & Audience QR Callout */}
            <div class="stage-right-col" style={{ display: 'flex', flexDirection: 'column', gap: 'var(--space-6)' }}>
                <StageRotationList upcomingQueue={upcomingQueue} />
                <StageSideQrCard
                    visible={Boolean(currentSinger)}
                    joinUrl={joinUrl}
                    joinCode={joinCode}
                    showQrModal={showQrModal}
                    onToggleEnlarge={onToggleEnlarge}
                />
            </div>
        </div>
    )
}

export function StageAnnouncementBanner({ announcement }) {
    if (!announcement) return null

    return (
        <div style={{
            marginTop: 'var(--space-6)',
            background: 'var(--color-accent-tint)',
            border: 'var(--border-width) solid var(--color-accent)',
            borderRadius: 'var(--radius-card)',
            padding: 'var(--space-4) var(--space-6)',
            display: 'flex',
            alignItems: 'center',
            gap: 'var(--space-4)',
            boxShadow: 'var(--shadow-sticker-accent)',
        }}>
            <span style={{ fontSize: '2rem' }} aria-hidden="true">📢</span>
            <div style={{ flex: 1 }}>
                <div style={{ fontSize: 'var(--text-xs)', color: 'var(--genre-accent)', fontWeight: 'var(--font-bold)', textTransform: 'uppercase', letterSpacing: '0.1em' }}>
                    Host Announcement
                </div>
                <div style={{ fontSize: 'var(--text-xl)', fontWeight: 'var(--font-bold)', color: 'var(--color-text-bright)', marginTop: '2px' }}>
                    {announcement}
                </div>
            </div>
        </div>
    )
}
