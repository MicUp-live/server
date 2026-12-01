import { useState, useEffect } from 'preact/hooks'
import QRCode from 'qrcode'
import { BrandIcon } from './BrandIcon'
import { Sheet } from './ui/Sheet.jsx'
import { Icon } from './ui/Icon.jsx'
import './QRCodeDisplay.css'

export function QRCodeDisplay({
    url,
    size = 240,
    showLogo = true,
    showCode = true,
    joinCode = '',
    title = 'Scan To Sing',
    subtitle = 'Point your phone camera to browse & request songs',
    allowEnlarge = true,
    enlarged = false,
    onToggleEnlarge = null,
    class: className = '',
}) {
    const [qrDataUrl, setQrDataUrl] = useState('')
    const [internalEnlarged, setInternalEnlarged] = useState(false)
    const [error, setError] = useState(null)

    const isEnlarged = onToggleEnlarge ? enlarged : internalEnlarged
    const setEnlarged = (val) => {
        if (onToggleEnlarge) onToggleEnlarge(val)
        else setInternalEnlarged(val)
    }

    useEffect(() => {
        if (!url) return
        let active = true

        QRCode.toDataURL(url, {
            width: 480, // High-res rendering for crispness on 4K/1080p TVs
            margin: 1,
            errorCorrectionLevel: 'H', // 30% error correction so center logo doesn't disrupt scanning
            color: {
                dark: '#090d16', // check-tokens-ignore: qrcode library requires hex color strings
                light: '#ffffff', // check-tokens-ignore: qrcode library requires hex color strings
            },
        })
            .then((dataUrl) => {
                if (active) setQrDataUrl(dataUrl)
            })
            .catch((err) => {
                console.error('Failed to generate QR code:', err)
                if (active) setError(err)
            })

        return () => {
            active = false
        }
    }, [url])

    if (!url) return null

    const centerLogoSize = Math.max(24, Math.round(size * 0.22))
    const displayUrl = url.replace(/^https?:\/\//, '')

    const cardContent = (
        <>
            <div
                class="qr-frame"
                style={{ width: `${size}px`, height: `${size}px` }}
            >
                {qrDataUrl ? (
                    <img
                        src={qrDataUrl}
                        alt={`QR code to join at ${url}`}
                        class="qr-image"
                        width={size}
                        height={size}
                    />
                ) : error ? (
                    <div class="qr-fallback">Unable to load QR</div>
                ) : (
                    <div class="qr-loading">Generating QR...</div>
                )}

                {showLogo && qrDataUrl && (
                    <div
                        class="qr-center-badge"
                        style={{
                            width: `${centerLogoSize}px`,
                            height: `${centerLogoSize}px`,
                        }}
                    >
                        <BrandIcon size={Math.round(centerLogoSize * 0.75)} glowing={false} />
                    </div>
                )}
            </div>

            {title && <div class="qr-title">{title}</div>}
            {subtitle && <div class="qr-subtitle">{subtitle}</div>}

            {showCode && joinCode && (
                <div class="qr-code-pill">
                    <span class="qr-code-label">CODE</span>
                    <span class="qr-code-value">{joinCode}</span>
                </div>
            )}

            <div class="qr-url-text">{displayUrl}</div>

            {allowEnlarge && (
                <div class="qr-hint">
                    <Icon name="maximize" size={13} />
                    <span>Click to Enlarge</span>
                </div>
            )}
        </>
    )

    return (
        <div class={`qr-container ${className}`}>
            {allowEnlarge ? (
                <button
                    type="button"
                    class="qr-card qr-card-interactive"
                    onClick={() => setEnlarged(true)}
                    title="Click to enlarge QR code"
                >
                    {cardContent}
                </button>
            ) : (
                <div class="qr-card">
                    {cardContent}
                </div>
            )}

            <Sheet
                open={isEnlarged}
                size="sm"
                title="Join The Show"
                subtitle="Point your camera at the screen to open the digital songbook"
                labelledBy="qr-modal-title"
                closeLabel="Close enlarged QR code"
                onClose={() => setEnlarged(false)}
            >
                <div class="qr-sheet-body">
                    <div class="qr-frame qr-frame-enlarged">
                        {qrDataUrl ? (
                            <img
                                src={qrDataUrl}
                                alt={`QR code to join at ${url}`}
                                class="qr-image"
                                width={320}
                                height={320}
                            />
                        ) : error ? (
                            <div class="qr-fallback">Unable to load QR</div>
                        ) : (
                            <div class="qr-loading">Generating QR...</div>
                        )}
                        {showLogo && qrDataUrl && (
                            <div class="qr-center-badge qr-center-badge--enlarged">
                                <BrandIcon size={52} />
                            </div>
                        )}
                    </div>

                    {joinCode && (
                        <div class="qr-modal-code-banner">
                            <span class="qr-modal-code-label">Show Code:</span>
                            <span class="qr-modal-code-value">{joinCode}</span>
                        </div>
                    )}

                    <div class="qr-modal-url">{url}</div>
                </div>
            </Sheet>
        </div>
    )
}
