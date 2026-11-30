import { Icon } from './Icon.jsx'

/**
 * Shared button. Variants: main (solid yellow, one per screen), primary (yellow
 * outline), secondary, ghost, danger (red outline + hatch), destructive (solid
 * red, End show only).
 * Sizes: sm, md, lg. Renders an <a> when `href` is given.
 */
export function Button({
    variant = 'secondary',
    size = 'md',
    icon,
    iconRight,
    block = false,
    href,
    type = 'button',
    class: className = '',
    children,
    ...rest
}) {
    const cls = [
        'ui-btn',
        `ui-btn--${variant}`,
        `ui-btn--${size}`,
        block ? 'ui-btn--block' : '',
        !children ? 'ui-btn--icon-only' : '',
        className,
    ].filter(Boolean).join(' ')
    const iconSize = size === 'lg' ? 20 : size === 'sm' ? 16 : 18
    const content = (
        <>
            {icon && <Icon name={icon} size={iconSize} />}
            {children && <span class="ui-btn__label">{children}</span>}
            {iconRight && <Icon name={iconRight} size={iconSize} />}
        </>
    )
    if (href) {
        return <a href={href} class={cls} {...rest}>{content}</a>
    }
    return <button type={type} class={cls} {...rest}>{content}</button>
}
