import { useEffect, useRef } from 'preact/hooks'
import { Icon } from './Icon.jsx'

/**
 * Modal / bottom-sheet shell: backdrop, title bar, close button, scrollable
 * body, optional sticky footer. Closes on Escape and backdrop click.
 * On narrow screens it docks to the bottom; on wide screens it centres.
 */
export function Sheet({
    open = true,
    title,
    subtitle,
    onClose,
    footer,
    size = 'md',
    labelledBy,
    class: className = '',
    children,
    ...rest
}) {
    const panelRef = useRef(null)
    const titleId = labelledBy || 'ui-sheet-title'

    useEffect(() => {
        if (!open) return undefined
        const onKey = (e) => {
            if (e.key === 'Escape') onClose?.()
        }
        document.addEventListener('keydown', onKey)
        const prev = document.activeElement
        panelRef.current?.focus?.()
        return () => {
            document.removeEventListener('keydown', onKey)
            prev?.focus?.()
        }
    }, [open, onClose])

    if (!open) return null

    return (
        <div class="ui-sheet-backdrop" onClick={(e) => { if (e.target === e.currentTarget) onClose?.() }}>
            <div
                ref={panelRef}
                class={`ui-sheet ui-sheet--${size} ${className}`.trim()}
                role="dialog"
                aria-modal="true"
                aria-labelledby={title ? titleId : undefined}
                tabIndex={-1}
                {...rest}
            >
                {(title || onClose) && (
                    <header class="ui-sheet__header">
                        <div class="ui-sheet__titles">
                            {title && <h2 id={titleId} class="ui-sheet__title">{title}</h2>}
                            {subtitle && <p class="ui-sheet__subtitle">{subtitle}</p>}
                        </div>
                        {onClose && (
                            <button type="button" class="ui-sheet__close" onClick={onClose} aria-label="Close">
                                <Icon name="x" size={20} />
                            </button>
                        )}
                    </header>
                )}
                <div class="ui-sheet__body">{children}</div>
                {footer && <footer class="ui-sheet__footer">{footer}</footer>}
            </div>
        </div>
    )
}
