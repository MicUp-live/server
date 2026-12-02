/**
 * Copy text to the clipboard using the Async Clipboard API with a synchronous
 * textarea + execCommand('copy') fallback for embedded browsers (e.g. OBS CEF).
 * Preserves and restores the caller's active focus even if copying fails.
 *
 * @param {string} text
 * @returns {Promise<boolean>}
 */
function legacyCopy(text) {
    if (typeof document === 'undefined' || !document.createElement || !document.body) {
        return false
    }
    const previousFocus = document.activeElement
    const field = document.createElement('textarea')
    field.value = text
    field.setAttribute('readonly', '')
    field.style.cssText = 'position:fixed;inset-block-start:0;opacity:0;pointer-events:none'
    document.body.appendChild(field)
    field.focus?.()
    field.select?.()
    field.setSelectionRange?.(0, text.length)
    try {
        return Boolean(document.execCommand?.('copy'))
    } catch {
        return false
    } finally {
        field.remove?.()
        previousFocus?.focus?.({ preventScroll: true })
    }
}

export async function copyText(text) {
    if (!text) return false
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
        try {
            await navigator.clipboard.writeText(text)
            return true
        } catch {
            // Fall back to execCommand when Clipboard API permission is denied (e.g. OBS CEF).
        }
    }
    return legacyCopy(text)
}
