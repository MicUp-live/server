export const PRERENDERED_ATTR = 'data-prerendered'
const SWAP_CLASS = 'app-prerender-swap'

/**
 * Mounts the app into `root`.
 *
 * A prerendered page (build-time HTML for `/` and `/why`) stays on screen while the live app
 * renders into a hidden sibling; once `renderInto` reports ready (session restored) the sibling
 * takes over `#app`. This avoids duplicate DOM, hydration mismatches, and a loading-spinner flash
 * for signed-in users. Plain shells render straight into `root`.
 */
export function mountApp(doc, root, renderInto) {
    if (!root.hasAttribute(PRERENDERED_ATTR)) {
        renderInto(root, null)
        return root
    }
    const live = doc.createElement('div')
    live.className = SWAP_CLASS
    live.hidden = true
    root.after(live)
    let swapped = false
    renderInto(live, () => {
        if (swapped) return
        swapped = true
        const id = root.id
        root.remove()
        live.id = id
        live.hidden = false
    })
    return live
}
