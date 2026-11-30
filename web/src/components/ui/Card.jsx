/**
 * Flat panel. `tone` tints the border.
 */
export function Card({ as: Tag = 'div', tone, pad = 'md', class: className = '', children, ...rest }) {
    const cls = [
        'ui-card',
        `ui-card--pad-${pad}`,
        tone ? `ui-card--${tone}` : '',
        className,
    ].filter(Boolean).join(' ')
    return <Tag class={cls} {...rest}>{children}</Tag>
}

/** Mono uppercase micro-label used for section and field captions. */
export function MicroLabel({ as: Tag = 'span', class: className = '', children, ...rest }) {
    return <Tag class={`ui-micro ${className}`.trim()} {...rest}>{children}</Tag>
}
