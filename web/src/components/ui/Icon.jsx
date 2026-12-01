/**
 * Small inline SVG line-icon set (24px grid, 2px stroke, currentColor).
 * Use instead of emoji for UI affordances.
 */
const PATHS = {
    check: 'M5 12.5l4.5 4.5L19 7.5',
    x: 'M6 6l12 12M18 6L6 18',
    plus: 'M12 5v14M5 12h14',
    more: 'M5 12h.01M12 12h.01M19 12h.01',
    chevronUp: 'M6 15l6-6 6 6',
    chevronDown: 'M6 9l6 6 6-6',
    chevronRight: 'M9 6l6 6-6 6',
    arrowUp: 'M12 19V5M6 11l6-6 6 6',
    arrowDown: 'M12 5v14M6 13l6 6 6-6',
    next: 'M6 5l9 7-9 7V5zM18 5v14',
    play: 'M7 5l12 7-12 7V5z',
    pause: 'M8 5v14M16 5v14',
    edit: 'M4 20h4L19 9l-4-4L4 16v4zM14 6l4 4',
    trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
    undo: 'M9 14L4 9l5-5M4 9h10a6 6 0 010 12h-3',
    mic: 'M12 3a3 3 0 00-3 3v6a3 3 0 006 0V6a3 3 0 00-3-3zM5 11a7 7 0 0014 0M12 18v3',
    music: 'M9 18V5l11-2v13M9 18a3 3 0 11-6 0 3 3 0 016 0zM20 16a3 3 0 11-6 0 3 3 0 016 0z',
    tv: 'M3 6h18v11H3zM8 21h8M12 17v4',
    qr: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h2v2h-2zM18 18h2v2h-2zM14 18h2M18 14h2',
    clock: 'M12 7v5l3 2M21 12a9 9 0 11-18 0 9 9 0 0118 0z',
    user: 'M16 8a4 4 0 11-8 0 4 4 0 018 0zM4 21a8 8 0 0116 0',
    users: 'M15 8a3 3 0 11-6 0 3 3 0 016 0zM3 20a6 6 0 0112 0M17 11a3 3 0 100-6M21 20a6 6 0 00-4-5.6',
    star: 'M12 3l2.8 5.7 6.2.9-4.5 4.4 1 6.2L12 17.3 6.5 20.2l1-6.2L3 9.6l6.2-.9L12 3z',
    alert: 'M12 9v4M12 17h.01M10.3 4l-8 14A2 2 0 004 21h16a2 2 0 001.7-3l-8-14a2 2 0 00-3.4 0z',
    info: 'M12 16v-5M12 8h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z',
    bell: 'M6 16V11a6 6 0 0112 0v5l2 2H4l2-2zM10 21h4',
    bellOff: 'M6 16V11a6 6 0 019-5.2M18 11v5l2 2H8M10 21h4M3 3l18 18',
    search: 'M11 18a7 7 0 100-14 7 7 0 000 14zM20 20l-4-4',
    list: 'M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01',
    settings: 'M12 15a3 3 0 100-6 3 3 0 000 6zM19 12a7 7 0 00-.1-1.2l2-1.6-2-3.4-2.4 1a7 7 0 00-2-1.2L14 3h-4l-.5 2.6a7 7 0 00-2 1.2l-2.4-1-2 3.4 2 1.6a7 7 0 000 2.4l-2 1.6 2 3.4 2.4-1a7 7 0 002 1.2L10 21h4l.5-2.6a7 7 0 002-1.2l2.4 1 2-3.4-2-1.6c.1-.4.1-.8.1-1.2z',
    megaphone: 'M3 11v2a1 1 0 001 1h2l5 4V6L6 10H4a1 1 0 00-1 1zM15 9a3 3 0 010 6M18 6a7 7 0 010 12',
    external: 'M14 4h6v6M20 4l-9 9M18 14v6H4V6h6',
    copy: 'M9 9h11v11H9zM5 15H4V4h11v1',
    refresh: 'M20 11a8 8 0 00-14.8-4M4 4v4h4M4 13a8 8 0 0014.8 4M20 20v-4h-4',
    note: 'M5 4h14v12l-4 4H5zM15 20v-4h4',
    lock: 'M6 11h12v10H6zM8 11V7a4 4 0 018 0v4',
    key: 'M7 15a4 4 0 113.9-5H21v3h-2v2h-3v-2h-4.1A4 4 0 017 15z',
    mail: 'M4 6h16v12H4zM4 7l8 6 8-6',
    download: 'M12 4v11M7 11l5 5 5-5M5 20h14',
    upload: 'M12 16V5M7 9l5-5 5 5M5 20h14',
    globe: 'M12 21a9 9 0 100-18 9 9 0 000 18zM3.6 9h16.8M3.6 15h16.8M12 3a14 14 0 010 18M12 3a14 14 0 000 18',
    eye: 'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 15a3 3 0 100-6 3 3 0 000 6z',
    share: 'M4 12v8h16v-8M16 6l-4-4-4 4M12 2v13',
    shuffle: 'M16 3h5v5M4 20L21 3M21 16v5h-5M15 15l6 6M4 4l5 5',
    sliders: 'M4 6h16M4 12h16M4 18h16M8 4v4M15 10v4M11 16v4',
    shield: 'M12 3l7 3v6c0 4.5-3 7.8-7 9-4-1.2-7-4.5-7-9V6l7-3z',
    folder: 'M3 6h6l2 2h10v11H3z',
    fileText: 'M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6',
    book: 'M4 5h6a2 2 0 012 2v12a2 2 0 00-2-2H4zM20 5h-6a2 2 0 00-2 2v12a2 2 0 012-2h6z',
    logOut: 'M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4M16 17l5-5-5-5M21 12H9',
    link: 'M10 13a5 5 0 007.5.5l2-2a5 5 0 00-7-7l-1.2 1.2M14 11a5 5 0 00-7.5-.5l-2 2a5 5 0 007 7l1.2-1.2',
    userPlus: 'M15 8a3 3 0 11-6 0 3 3 0 016 0zM3 20a6 6 0 0112 0M19 8v6M16 11h6',
    printer: 'M6 9V4h12v5M6 18H4a2 2 0 01-2-2v-5a2 2 0 012-2h16a2 2 0 012 2v5a2 2 0 01-2 2h-2M6 14h12v6H6z',
    ban: 'M12 21a9 9 0 100-18 9 9 0 000 18zM5.6 5.6l12.8 12.8',
    maximize: 'M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7',
    sparkles: 'M12 3l1.8 4.2L18 9l-4.2 1.8L12 15l-1.8-4.2L6 9l4.2-1.8zM19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9z',
    message: 'M4 5h16v11H8l-4 4V5z',
}

export const ICON_NAMES = Object.freeze(Object.keys(PATHS))

export function Icon({ name, size = 18, title, class: className = '', strokeWidth = 2, ...rest }) {
    const d = PATHS[name]
    if (!d) return null
    return (
        <svg
            class={`ui-icon ${className}`.trim()}
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width={strokeWidth}
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden={title ? undefined : 'true'}
            role={title ? 'img' : undefined}
            focusable="false"
            {...rest}
        >
            {title && <title>{title}</title>}
            <path d={d} />
        </svg>
    )
}
