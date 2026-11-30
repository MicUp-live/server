import { useId } from 'preact/hooks'

/**
 * MicUp.live sticker-style stage microphone brand mark.
 * Vectorized from the canonical brand emblem: warm black tile, tilted yellow
 * stage mic with mesh grille and wavy cord, coral anger vein, cyan sparkles,
 * and orange music note + excitement lines.
 */
export function BrandIcon({ size = 28, glowing = false, class: className = '', showTile = true }) {
    void glowing
    const grilleClipId = `micupGrilleClip-${useId().replace(/:/g, '')}`
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 128 128"
            fill="none"
            xmlns="http://www.w3.org/2000/svg"
            class={`brand-icon ${className}`}
            style={{ display: 'inline-block', verticalAlign: 'middle', flexShrink: 0 }}
            aria-hidden="true"
        >
            <defs>
                <clipPath id={grilleClipId}>
                    <circle cx="62" cy="34" r="20.5" />
                </clipPath>
            </defs>

            {/* Warm black sticker tile */}
            {showTile && (
                <rect x="2" y="2" width="124" height="124" rx="26" fill="#14110f" />
            )}

            {/* Cyan 4-point sparkles (upper-left) */}
            <path
                d="M31 21 C32.5 29.5 34.5 31.5 43 33 C34.5 34.5 32.5 36.5 31 45 C29.5 36.5 27.5 34.5 19 33 C27.5 31.5 29.5 29.5 31 21 Z"
                fill="#4ce0ff"
                stroke="#0b0b10"
                strokeWidth="2.5"
                strokeLinejoin="round"
            />
            <path
                d="M36 46 C36.9 50.6 38.1 51.8 42.5 52.5 C38.1 53.2 36.9 54.4 36 59 C35.1 54.4 33.9 53.2 29.5 52.5 C33.9 51.8 35.1 50.6 36 46 Z"
                fill="#4ce0ff"
                stroke="#0b0b10"
                strokeWidth="2.2"
                strokeLinejoin="round"
            />

            {/* Orange eighth-note music note (lower-left) */}
            <g transform="translate(17 70) rotate(-10)">
                <path
                    d="M11 21 V4 C11 2.8 12 2 13.2 2.3 L22 4.8 C23.2 5.2 24 6.2 24 7.4 V11 C24 12.1 23 12.7 21.8 12.3 L15 10.2 V22.5 C15 26 11.8 28.5 7.8 28.5 C4 28.5 1.5 26.2 1.5 23.2 C1.5 20.1 4.5 17.8 8.3 17.8 C9.4 17.8 10.3 18 11 18.4 Z"
                    fill="#ff6b35"
                    stroke="#0b0b10"
                    strokeWidth="2.8"
                    strokeLinejoin="round"
                />
            </g>

            {/* Orange excitement lines (lower-right) */}
            <g stroke="#0b0b10" strokeLinecap="round">
                <line x1="99" y1="69" x2="112" y2="66" strokeWidth="7.5" />
                <line x1="95" y1="77" x2="109" y2="85" strokeWidth="7.5" />
                <line x1="88" y1="84" x2="93" y2="97" strokeWidth="7.5" />
            </g>
            <g stroke="#ff6b35" strokeLinecap="round">
                <line x1="99" y1="69" x2="112" y2="66" strokeWidth="4.2" />
                <line x1="95" y1="77" x2="109" y2="85" strokeWidth="4.2" />
                <line x1="88" y1="84" x2="93" y2="97" strokeWidth="4.2" />
            </g>

            {/* Stage microphone angled clockwise (~24 deg) */}
            <g transform="rotate(24 62 66)">
                {/* Wavy yellow cord */}
                <path
                    d="M62 103 C62 115 70 118 79 110 C87 103 95 104 101 112"
                    stroke="#0b0b10"
                    strokeWidth="7.5"
                    strokeLinecap="round"
                    fill="none"
                />
                <path
                    d="M62 103 C62 115 70 118 79 110 C87 103 95 104 101 112"
                    stroke="#ffd633"
                    strokeWidth="3.8"
                    strokeLinecap="round"
                    fill="none"
                />

                {/* Base XLR connector nub */}
                <path
                    d="M55 96 H69 L66.5 104 H57.5 L55 96 Z"
                    fill="#eab308"
                    stroke="#0b0b10"
                    strokeWidth="2.8"
                    strokeLinejoin="round"
                />

                {/* Tapered yellow handle */}
                <path
                    d="M49 57 H75 L69.5 96.5 H54.5 L49 57 Z"
                    fill="#ffd633"
                    stroke="#0b0b10"
                    strokeWidth="3"
                    strokeLinejoin="round"
                />
                {/* Amber right-side handle shading */}
                <path
                    d="M67.5 58.5 H73.3 L68.2 95 H64 C66.2 82 67.2 70 67.5 58.5 Z"
                    fill="#eab308"
                />
                {/* White specular highlight */}
                <line
                    x1="54.2"
                    y1="65"
                    x2="57.2"
                    y2="87"
                    stroke="#ffffff"
                    strokeWidth="3.2"
                    strokeLinecap="round"
                    opacity="0.92"
                />

                {/* Handle neck collar */}
                <rect
                    x="47"
                    y="52"
                    width="30"
                    height="6.5"
                    rx="3.2"
                    fill="#ffd633"
                    stroke="#0b0b10"
                    strokeWidth="2.8"
                />

                {/* Grey mesh grille sphere */}
                <circle
                    cx="62"
                    cy="34"
                    r="21"
                    fill="#737985"
                    stroke="#0b0b10"
                    strokeWidth="3"
                />
                {/* Grille subtle right shadow */}
                <path
                    d="M64 14 A21 21 0 0 1 64 54 A17 21 0 0 0 64 14 Z"
                    fill="#575d68"
                />
                {/* Diamond wire mesh lattice clipped to grille */}
                <g clipPath={`url(#${grilleClipId})`} stroke="#f3e3b0" strokeWidth="1.5" opacity="0.88">
                    <g transform="translate(-10 -8)">
                        <path d="M40 16 L84 60 M48 12 L90 54 M36 24 L76 64 M58 10 L92 44 M34 34 L66 66" />
                        <path d="M84 16 L40 60 M76 12 L34 54 M88 24 L48 64 M66 10 L32 44 M90 34 L58 66" />
                    </g>
                </g>

                {/* Equatorial yellow mic band */}
                <path
                    d="M40.5 35.5 Q62 41 83.5 35.5 L83 41.5 Q62 47 41 41.5 Z"
                    fill="#ffd633"
                    stroke="#0b0b10"
                    strokeWidth="2.6"
                    strokeLinejoin="round"
                />
            </g>

            {/* Red/Coral anime anger vein (upper-right) */}
            <g transform="translate(81 18)">
                <path
                    d="M12 2 C12 9 9 12 2 12"
                    stroke="#0b0b10"
                    strokeWidth="8"
                    strokeLinecap="round"
                    fill="none"
                />
                <path
                    d="M28 12 C21 12 18 9 18 2"
                    stroke="#0b0b10"
                    strokeWidth="8"
                    strokeLinecap="round"
                    fill="none"
                />
                <path
                    d="M2 18 C9 18 12 21 12 28"
                    stroke="#0b0b10"
                    strokeWidth="8"
                    strokeLinecap="round"
                    fill="none"
                />
                <path
                    d="M18 28 C18 21 21 18 28 18"
                    stroke="#0b0b10"
                    strokeWidth="8"
                    strokeLinecap="round"
                    fill="none"
                />
                <path
                    d="M12 2 C12 9 9 12 2 12"
                    stroke="#ff3b5c"
                    strokeWidth="4.2"
                    strokeLinecap="round"
                    fill="none"
                />
                <path
                    d="M28 12 C21 12 18 9 18 2"
                    stroke="#ff3b5c"
                    strokeWidth="4.2"
                    strokeLinecap="round"
                    fill="none"
                />
                <path
                    d="M2 18 C9 18 12 21 12 28"
                    stroke="#ff3b5c"
                    strokeWidth="4.2"
                    strokeLinecap="round"
                    fill="none"
                />
                <path
                    d="M18 28 C18 21 21 18 28 18"
                    stroke="#ff3b5c"
                    strokeWidth="4.2"
                    strokeLinecap="round"
                    fill="none"
                />
            </g>
        </svg>
    )
}
