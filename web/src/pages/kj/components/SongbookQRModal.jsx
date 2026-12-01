import { useEffect, useId, useRef, useState } from 'preact/hooks'
import {
    buildQrFilename,
    buildSongbookPublicUrl,
    downloadDataUrl,
    downloadSvg,
    generateSongbookQrPngDataUrl,
    generateSongbookQrSvg,
} from '../../../utils/qrExport.js'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import './SongbookQRModal.css'

export function SongbookQRModal({ songbook, onClose }) {
    const feedbackTimerRef = useRef(null)
    const bodyRef = useRef(null)
    const titleId = useId()
    const [pngDataUrl, setPngDataUrl] = useState('')
    const [loading, setLoading] = useState(false)
    const [error, setError] = useState('')
    const [downloading, setDownloading] = useState('')
    const [feedback, setFeedback] = useState({ type: 'info', text: '' })

    const url = songbook
        ? buildSongbookPublicUrl(songbook, typeof window !== 'undefined' ? window.location.origin : '')
        : ''

    const showFeedback = (text, type = 'info') => {
        if (feedbackTimerRef.current) clearTimeout(feedbackTimerRef.current)
        setFeedback({ type, text })
        feedbackTimerRef.current = setTimeout(() => {
            setFeedback({ type: 'info', text: '' })
            feedbackTimerRef.current = null
        }, 3000)
    }

    useEffect(() => () => {
        if (feedbackTimerRef.current) clearTimeout(feedbackTimerRef.current)
    }, [])

    useEffect(() => {
        if (!url) {
            setPngDataUrl('')
            setError('')
            setLoading(false)
            setFeedback({ type: 'info', text: '' })
            return
        }

        let active = true
        setPngDataUrl('')
        setLoading(true)
        setError('')
        setFeedback({ type: 'info', text: '' })

        generateSongbookQrPngDataUrl(url, 1200)
            .then((dataUrl) => {
                if (active) setPngDataUrl(dataUrl)
            })
            .catch((err) => {
                console.error('Failed to generate songbook QR code:', err)
                if (active) setError('Unable to generate QR code.')
            })
            .finally(() => {
                if (active) setLoading(false)
            })

        return () => {
            active = false
        }
    }, [url])

    const handleCopyLink = async () => {
        if (!url) return
        try {
            await navigator.clipboard.writeText(url)
            showFeedback('Share link copied')
        } catch {
            const container = bodyRef.current || document.body
            const input = document.createElement('textarea')
            input.value = url
            input.setAttribute('readonly', '')
            input.style.position = 'fixed'
            input.style.opacity = '0'
            container.append(input)
            input.select()
            input.setSelectionRange(0, input.value.length)
            const copied = document.execCommand('copy')
            input.remove()
            if (copied) {
                showFeedback('Share link copied')
            } else {
                showFeedback('Could not copy link automatically', 'error')
            }
        }
    }

    const handleDownloadPng = async () => {
        if (!songbook || !url || downloading) return
        setDownloading('png')
        try {
            const dataUrl = pngDataUrl || await generateSongbookQrPngDataUrl(url, 1200)
            downloadDataUrl(dataUrl, buildQrFilename(songbook, 'png'))
            showFeedback('QR code PNG downloaded')
        } catch (err) {
            console.error('Failed to download QR PNG:', err)
            showFeedback('Failed to download PNG', 'error')
        } finally {
            setDownloading('')
        }
    }

    const handleDownloadSvg = async () => {
        if (!songbook || !url || downloading) return
        setDownloading('svg')
        try {
            const svg = await generateSongbookQrSvg(url)
            downloadSvg(svg, buildQrFilename(songbook, 'svg'))
            showFeedback('QR code SVG downloaded')
        } catch (err) {
            console.error('Failed to download QR SVG:', err)
            showFeedback('Failed to download SVG', 'error')
        } finally {
            setDownloading('')
        }
    }

    if (!songbook) return null

    return (
        <Sheet
            open
            size="sm"
            title={songbook.name}
            subtitle="Songbook QR Code"
            labelledBy={titleId}
            closeLabel="Close QR code dialog"
            onClose={onClose}
        >
            <div ref={bodyRef} class="songbook-qr-body">
                <div class="songbook-qr-preview-card">
                    {pngDataUrl ? (
                        <img
                            src={pngDataUrl}
                            alt={`QR code for ${songbook.name}`}
                            class="songbook-qr-preview-img"
                            width="224"
                            height="224"
                        />
                    ) : error ? (
                        <div class="songbook-qr-status">{error}</div>
                    ) : (
                        <div class="songbook-qr-status">{loading ? 'Generating QR...' : 'No public link'}</div>
                    )}
                </div>

                <div class="songbook-qr-url-box">
                    <span class="songbook-qr-url-text" title={url}>{url}</span>
                    <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={handleCopyLink}
                        disabled={!url}
                    >
                        <Icon name="copy" size={14} />
                        Copy
                    </Button>
                </div>

                <p class="songbook-qr-hint">
                    High-contrast print-ready QR code. Use PNG (1200×1200) for flyers &amp; table tents, or SVG for large posters and print shops.
                </p>

                <div class="songbook-qr-actions">
                    <Button
                        type="button"
                        variant="primary"
                        onClick={handleDownloadPng}
                        disabled={!url || !!downloading}
                        autofocus
                    >
                        <Icon name="download" size={16} />
                        {downloading === 'png' ? 'Preparing...' : 'Download PNG'}
                    </Button>
                    <Button
                        type="button"
                        variant="secondary"
                        onClick={handleDownloadSvg}
                        disabled={!url || !!downloading}
                    >
                        <Icon name="download" size={16} />
                        {downloading === 'svg' ? 'Preparing...' : 'Download SVG'}
                    </Button>
                </div>

                <div
                    class={`songbook-qr-feedback${feedback.type === 'error' ? ' songbook-qr-feedback-error' : ''}`}
                    role={feedback.type === 'error' ? 'alert' : 'status'}
                    aria-live="polite"
                >
                    {feedback.text}
                </div>
            </div>
        </Sheet>
    )
}
