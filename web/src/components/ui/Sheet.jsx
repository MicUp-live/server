import { useId, useLayoutEffect, useRef } from 'preact/hooks'
import { Icon } from './Icon.jsx'

const CONTROL_SELECTOR = 'a[href], button, input, select, textarea, summary, [contenteditable="true"], [tabindex]'

function containTab(event, panel) {
    const controls = [...panel.querySelectorAll(CONTROL_SELECTOR)].filter(control =>
        control.tabIndex >= 0 && !control.matches(':disabled') &&
        !control.closest('[inert], [aria-hidden="true"]') && control.getClientRects().length > 0
    )
    const current = document.activeElement
    const first = controls[0]
    const last = controls.at(-1)
    const outsideControls = !controls.includes(current)
    if (outsideControls || (event.shiftKey ? current === first : current === last)) {
        event.preventDefault()
        const next = (event.shiftKey ? last : first) || panel
        next.focus()
    }
}

/**
 * Modal / bottom-sheet shell: backdrop, title bar, close button, scrollable
 * body, optional sticky footer. Closes on Escape and backdrop click.
 * On narrow screens it docks to the bottom; on wide screens it centres.
 */
export function Sheet({
    open = true,
    title,
    subtitle,
    eyebrow,
    headerActions,
    onClose,
    closeLabel = 'Close',
    footer,
    size = 'md',
    tone = 'default',
    labelledBy,
    class: className = '',
    children,
    ...rest
}) {
    const panelRef = useRef(null)
    const closeRef = useRef(onClose)
    const pressedBackdropRef = useRef(false)
    closeRef.current = onClose
    const fallbackTitleId = useId()
    const titleId = labelledBy || fallbackTitleId

    useLayoutEffect(() => {
        if (!open || typeof document === 'undefined') return undefined
        const panel = panelRef.current
        if (!panel) return undefined
        const onKey = (e) => {
            if (e.isComposing || e.defaultPrevented) return
            const sheets = typeof document.querySelectorAll === 'function'
                ? document.querySelectorAll('.ui-sheet[aria-modal="true"]')
                : []
            if (sheets.length > 0 && sheets[sheets.length - 1] !== panel) return
            if (e.key === 'Tab') containTab(e, panel)
            if (e.key === 'Escape' && closeRef.current) {
                e.preventDefault()
                closeRef.current()
            }
        }
        if (typeof document.addEventListener === 'function') {
            document.addEventListener('keydown', onKey)
        }
        const prev = document.activeElement
        panel.focus?.()
        return () => {
            if (typeof document.removeEventListener === 'function') {
                document.removeEventListener('keydown', onKey)
            }
            if (prev?.isConnected) prev.focus?.()
        }
    }, [open])

    if (!open) return null

    const toneClass = tone && tone !== 'default' ? `ui-sheet--${tone}` : ''

    return (
        <div
            class="ui-sheet-backdrop"
            onPointerDown={(e) => {
                pressedBackdropRef.current = e.target === e.currentTarget
            }}
            onClick={(e) => {
                if (pressedBackdropRef.current && e.target === e.currentTarget) {
                    onClose?.()
                }
                pressedBackdropRef.current = false
            }}
            onKeyDown={(e) => {
                if (e.key === 'Escape' && !e.isComposing && !e.defaultPrevented) {
                    e.stopPropagation()
                    onClose?.()
                }
            }}
        >
            <div
                ref={panelRef}
                class={`ui-sheet ui-sheet--${size} ${toneClass} ${className}`.trim()}
                role="dialog"
                aria-modal="true"
                aria-labelledby={title ? titleId : undefined}
                tabIndex={-1}
                {...rest}
            >
                {(title || eyebrow || headerActions || onClose) && (
                    <header class="ui-sheet__header">
                        <div class="ui-sheet__titles">
                            {eyebrow && <div class="ui-sheet__eyebrow">{eyebrow}</div>}
                            {title && <h2 id={titleId} class="ui-sheet__title">{title}</h2>}
                            {subtitle && <p class="ui-sheet__subtitle">{subtitle}</p>}
                        </div>
                        {(headerActions || onClose) && (
                            <div class="ui-sheet__tools">
                                {headerActions}
                                {onClose && (
                                    <button type="button" class="ui-sheet__close" onClick={onClose} aria-label={closeLabel}>
                                        <Icon name="x" size={20} />
                                    </button>
                                )}
                            </div>
                        )}
                    </header>
                )}
                <div class="ui-sheet__body">{children}</div>
                {footer && <footer class="ui-sheet__footer">{footer}</footer>}
            </div>
        </div>
    )
}
