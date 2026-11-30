/**
 * One badge shape: mono uppercase micro-label. Tones: neutral, accent,
 * chorus, success, live, warning, error.
 */
export function Badge({ tone = 'neutral', solid = false, class: className = '', children, ...rest }) {
    const cls = ['ui-badge', `ui-badge--${tone}`, solid ? 'ui-badge--solid' : '', className]
        .filter(Boolean).join(' ')
    return <span class={cls} {...rest}>{children}</span>
}

/** Badge driven by the shared status vocabulary (see status.js). */
export function StatusBadge({ status, solid = false, ...rest }) {
    if (!status) return null
    return (
        <Badge tone={status.tone} solid={solid} data-status={status.key} {...rest}>
            {status.label}
        </Badge>
    )
}
