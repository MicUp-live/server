/**
 * Decorative sticker-style anime emotion symbols matching BrandIcon's bold
 * ink-dark outlines. Strictly decorative (aria-hidden="true"); never use as a
 * substitute for accessible status icons or text labels.
 */
export function SparkleSymbol({ size = 28, class: className = '', style }) {
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 36 36"
            fill="none"
            xmlns="http://www.w3.org/2000/svg"
            class={`emotion-symbol ${className}`}
            style={style}
            aria-hidden="true"
        >
            <path
                d="M14 4 C15.4 11.2 17.2 13 24.5 14.5 C17.2 16 15.4 17.8 14 25 C12.6 17.8 10.8 16 3.5 14.5 C10.8 13 12.6 11.2 14 4 Z"
                fill="#4ce0ff"
                stroke="#0b0b10"
                strokeWidth="2.4"
                strokeLinejoin="round"
            />
            <path
                d="M27.5 21.5 C28.2 25.1 29.1 26 32.5 26.5 C29.1 27 28.2 27.9 27.5 31.5 C26.8 27.9 25.9 27 22.5 26.5 C25.9 26 26.8 25.1 27.5 21.5 Z"
                fill="#4ce0ff"
                stroke="#0b0b10"
                strokeWidth="2"
                strokeLinejoin="round"
            />
        </svg>
    )
}

export function AngerVeinSymbol({ size = 28, class: className = '', style }) {
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 32 32"
            fill="none"
            xmlns="http://www.w3.org/2000/svg"
            class={`emotion-symbol ${className}`}
            style={style}
            aria-hidden="true"
        >
            <g stroke="#0b0b10" strokeWidth="7" strokeLinecap="round">
                <path d="M13 3 C13 10 10 13 3 13" />
                <path d="M29 13 C22 13 19 10 19 3" />
                <path d="M3 19 C10 19 13 22 13 29" />
                <path d="M19 29 C19 22 22 19 29 19" />
            </g>
            <g stroke="#ff3b5c" strokeWidth="3.8" strokeLinecap="round">
                <path d="M13 3 C13 10 10 13 3 13" />
                <path d="M29 13 C22 13 19 10 19 3" />
                <path d="M3 19 C10 19 13 22 13 29" />
                <path d="M19 29 C19 22 22 19 29 19" />
            </g>
        </svg>
    )
}

export function ExcitementLinesSymbol({ size = 28, class: className = '', style }) {
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 32 32"
            fill="none"
            xmlns="http://www.w3.org/2000/svg"
            class={`emotion-symbol ${className}`}
            style={style}
            aria-hidden="true"
        >
            <g stroke="#0b0b10" strokeWidth="6.8" strokeLinecap="round">
                <line x1="12" y1="9" x2="26" y2="5" />
                <line x1="10" y1="16" x2="27" y2="18" />
                <line x1="7" y1="22" x2="18" y2="29" />
            </g>
            <g stroke="#ff6b35" strokeWidth="3.6" strokeLinecap="round">
                <line x1="12" y1="9" x2="26" y2="5" />
                <line x1="10" y1="16" x2="27" y2="18" />
                <line x1="7" y1="22" x2="18" y2="29" />
            </g>
        </svg>
    )
}

export function MusicNoteSymbol({ size = 28, class: className = '', style }) {
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 32 32"
            fill="none"
            xmlns="http://www.w3.org/2000/svg"
            class={`emotion-symbol ${className}`}
            style={style}
            aria-hidden="true"
        >
            <path
                d="M14 21.5 V6 C14 4.8 15 4 16.2 4.3 L24 6.5 C25.1 6.9 25.8 7.8 25.8 9 V12.3 C25.8 13.4 24.8 14 23.6 13.6 L17.6 11.7 V23 C17.6 26.3 14.6 28.6 10.9 28.6 C7.3 28.6 5 26.4 5 23.6 C5 20.7 7.8 18.6 11.4 18.6 C12.4 18.6 13.3 18.8 14 19.2 Z"
                fill="#ff6b35"
                stroke="#0b0b10"
                strokeWidth="2.6"
                strokeLinejoin="round"
            />
        </svg>
    )
}
