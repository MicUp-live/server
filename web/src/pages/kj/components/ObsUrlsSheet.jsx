import { useState, useEffect, useRef } from 'preact/hooks'
import { Badge } from '../../../components/ui/Badge.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { showToast } from '../../../components/Toast.jsx'
import { copyText } from '../../../utils/clipboard.js'
import { buildObsUrls } from '../../overlays/overlayState.js'
import './ObsStudioBar.css'

export function ObsUrlsSheet({ isOpen, onClose, currentEvent }) {
    const [nowPlayingDuration, setNowPlayingDuration] = useState(12)
    const [tickerPos, setTickerPos] = useState('bottom')
    const [alertsIncludeJoined, setAlertsIncludeJoined] = useState(false)
    const [copiedKey, setCopiedKey] = useState('')
    const copyTimerRef = useRef(null)

    useEffect(() => () => {
        if (copyTimerRef.current) clearTimeout(copyTimerRef.current)
    }, [])

    if (!isOpen || !currentEvent) return null

    const origin = typeof window !== 'undefined' ? window.location.origin : 'https://micup.live'
    const urls = buildObsUrls(origin, currentEvent.id, {
        nowPlayingDuration,
        tickerPos,
        alertsIncludeJoined,
    })

    const handleCopy = async (key, label, value) => {
        const ok = await copyText(value)
        if (ok) {
            if (copyTimerRef.current) clearTimeout(copyTimerRef.current)
            setCopiedKey(key)
            copyTimerRef.current = setTimeout(() => {
                copyTimerRef.current = null
                setCopiedKey('')
            }, 2000)
            showToast(`Copied ${label} URL`)
        } else {
            showToast('Failed to copy URL', 'error')
        }
    }

    const items = [
        {
            key: 'dock',
            title: 'OBS Custom Browser Dock',
            badge: '350×800+',
            description: 'Add under OBS Docks → Custom Browser Docks for live queue control and optional Studio Mode switching.',
            url: urls.dock,
        },
        {
            key: 'stage',
            title: 'Stage Display (Full-Screen Scene)',
            badge: '1920×1080',
            description: 'Add as a Browser Source in your Stage / Intermission scene alongside your background music.',
            url: urls.stage,
        },
        {
            key: 'nowPlaying',
            title: 'Now Playing Lower-Third (Transparent)',
            badge: '1920×1080',
            description: 'Animates in when the stage singer changes or the deck scene goes live. Keep "Shutdown source when not visible" unchecked.',
            url: urls.nowPlaying,
            options: (
                <div class="obs-url-options">
                    <Button
                        size="sm"
                        variant={nowPlayingDuration === 12 ? 'primary' : 'ghost'}
                        onClick={() => setNowPlayingDuration(12)}
                    >
                        12s Auto-hide
                    </Button>
                    <Button
                        size="sm"
                        variant={nowPlayingDuration === 0 ? 'primary' : 'ghost'}
                        onClick={() => setNowPlayingDuration(0)}
                    >
                        Always On
                    </Button>
                </div>
            ),
        },
        {
            key: 'ticker',
            title: 'Rotation Ticker Strip (Transparent)',
            badge: '1920×1080',
            description: 'Horizontal bar showing the join code, compact QR, and next 4 singers in rotation.',
            url: urls.ticker,
            options: (
                <div class="obs-url-options">
                    <Button
                        size="sm"
                        variant={tickerPos === 'bottom' ? 'primary' : 'ghost'}
                        onClick={() => setTickerPos('bottom')}
                    >
                        Bottom
                    </Button>
                    <Button
                        size="sm"
                        variant={tickerPos === 'top' ? 'primary' : 'ghost'}
                        onClick={() => setTickerPos('top')}
                    >
                        Top
                    </Button>
                </div>
            ),
        },
        {
            key: 'alerts',
            title: 'On-Deck Alerts (Transparent)',
            badge: '1920×1080',
            description: 'Top-right toast when a new singer moves into On Deck. Keep "Shutdown source when not visible" unchecked.',
            url: urls.alerts,
            options: (
                <label class="obs-dock-check">
                    <input
                        type="checkbox"
                        checked={alertsIncludeJoined}
                        onChange={(e) => setAlertsIncludeJoined(e.currentTarget.checked)}
                    />
                    <span>Also alert when new singers join the queue (?joined=1)</span>
                </label>
            ),
        },
    ]

    return (
        <Sheet
            open
            size="lg"
            title="OBS Studio URLs"
            subtitle={currentEvent.venue_name ? `${currentEvent.venue_name} — ${currentEvent.name}` : currentEvent.name}
            labelledBy="obs-urls-title"
            closeLabel="Close OBS Studio URLs"
            onClose={onClose}
            footer={
                <>
                    <Button
                        href="/docs/help/obs-studio.html"
                        target="_blank"
                        rel="noopener noreferrer"
                        variant="ghost"
                        icon="book"
                        data-native
                    >
                        OBS Setup Guide
                    </Button>
                    <Button variant="secondary" onClick={onClose}>
                        Done
                    </Button>
                </>
            }
        >
            <div class="obs-urls-list">
                {items.map((item) => {
                    const isCopied = copiedKey === item.key
                    return (
                        <div key={item.key} class="obs-url-card">
                            <div class="obs-url-head">
                                <span class="obs-url-title">{item.title}</span>
                                <Badge tone="neutral">{item.badge}</Badge>
                            </div>
                            <p class="obs-url-desc">{item.description}</p>
                            {item.options}
                            <div class="obs-url-row">
                                <code class="obs-url-code" title={item.url}>{item.url}</code>
                                <Button
                                    variant={isCopied ? 'go' : 'secondary'}
                                    size="sm"
                                    icon={isCopied ? 'check' : 'copy'}
                                    onClick={() => void handleCopy(item.key, item.title, item.url)}
                                >
                                    {isCopied ? 'Copied' : 'Copy'}
                                </Button>
                            </div>
                        </div>
                    )
                })}
            </div>
        </Sheet>
    )
}
