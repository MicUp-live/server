// Pure HTML helpers for the build-time prerender (see prerender-plugin.js).

const MOUNT_POINT = '<div id="app"></div>'
const PRERENDERED_MOUNT = '<div id="app" data-prerendered>'

function escapeHtml(value) {
    return value.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')
}

/** Replaces the whole tag that starts with `marker`; fails loudly if the template drifts. */
export function replaceTag(html, marker, tag) {
    const start = html.indexOf(marker)
    if (start === -1) throw new Error(`prerender: "${marker}" not found in index.html`)
    const end = html.indexOf('>', start) + 1
    return html.slice(0, start) + tag + html.slice(end)
}

export function replaceTitle(html, title) {
    const start = html.indexOf('<title>')
    const end = html.indexOf('</title>')
    if (start === -1 || end === -1) throw new Error('prerender: <title> not found in index.html')
    return `${html.slice(0, start)}<title>${escapeHtml(title)}</title>${html.slice(end + '</title>'.length)}`
}

/** Applies a page's own head metadata to the app shell's head (no duplicate tags). */
export function applyPageHead(html, { title, description, ogDescription, url }) {
    let out = replaceTitle(html, title)
    out = replaceTag(out, '<meta\n      name="description"', `<meta name="description" content="${escapeHtml(description)}" />`)
    out = replaceTag(out, '<link rel="canonical"', `<link rel="canonical" href="${url}" />`)
    out = replaceTag(out, '<meta property="og:title"', `<meta property="og:title" content="${escapeHtml(title)}" />`)
    out = replaceTag(out, '<meta\n      property="og:description"', `<meta property="og:description" content="${escapeHtml(ogDescription)}" />`)
    out = replaceTag(out, '<meta property="og:url"', `<meta property="og:url" content="${url}" />`)
    out = replaceTag(out, '<meta name="twitter:title"', `<meta name="twitter:title" content="${escapeHtml(title)}" />`)
    out = replaceTag(out, '<meta\n      name="twitter:description"', `<meta name="twitter:description" content="${escapeHtml(ogDescription)}" />`)
    return out
}

export function injectBody(html, body) {
    if (!html.includes(MOUNT_POINT)) throw new Error('prerender: empty #app mount point not found in index.html')
    return html.replace(MOUNT_POINT, () => `${PRERENDERED_MOUNT}${body}</div>`)
}
