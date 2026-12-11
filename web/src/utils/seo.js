export const SITE_ORIGIN = 'https://micup.live'
const SITE_TITLE = 'MicUp.live — Karaoke song requests and live queue'
const NOT_FOUND_TITLE = 'Page not found — MicUp.live'
const FALLBACK_TITLE = 'MicUp.live'
const WHY_TITLE = 'Why MicUp.live? | Karaoke songbooks and live show control'

// The only client routes meant for search results. Everything else is noindex.
const INDEXABLE_ROUTES = {
    '/': SITE_TITLE,
    '/why': WHY_TITLE,
}

// Head metadata the build stamps into prerendered pages whose copy differs from the app shell.
export const PRERENDERED_PAGE_META = {
    '/why': {
        title: WHY_TITLE,
        description:
            'Turn the karaoke library you already own into a searchable songbook. Import from VirtualDJ, OpenKJ, and more, run the live queue with fair rotation, and drive stage displays from one place.',
        ogDescription: 'Turn your karaoke library into a searchable songbook and run the live queue from one place.',
    },
}

// Routes the router knows about but that are private or ephemeral, by first path segment.
const NOINDEX_TITLES = {
    login: 'Sign in — MicUp.live',
    favorites: 'My Favorites — MicUp.live',
    'verify-email': FALLBACK_TITLE,
    'reset-password': FALLBACK_TITLE,
    invitations: FALLBACK_TITLE,
    kj: FALLBACK_TITLE,
    stage: FALLBACK_TITLE,
    kiosk: FALLBACK_TITLE,
    e: FALLBACK_TITLE,
    event: FALLBACK_TITLE,
    book: FALLBACK_TITLE,
    docs: FALLBACK_TITLE,
}

export function normalizePath(rawPath) {
    const path = String(rawPath || '/').split(/[?#]/)[0] || '/'
    let end = path.length
    while (end > 1 && path.charAt(end - 1) === '/') end--
    return path.slice(0, end)
}

/** Describes the head metadata a client route should expose to crawlers. */
export function routeSeo(rawPath) {
    const path = normalizePath(rawPath)
    if (Object.hasOwn(INDEXABLE_ROUTES, path)) {
        return { title: INDEXABLE_ROUTES[path], indexable: true, canonical: `${SITE_ORIGIN}${path === '/' ? '/' : path}` }
    }
    const firstSegment = path.split('/')[1]
    const title = Object.hasOwn(NOINDEX_TITLES, firstSegment) ? NOINDEX_TITLES[firstSegment] : NOT_FOUND_TITLE
    return { title, indexable: false, canonical: '' }
}

function upsertHeadElement(doc, selector, tag, attrs) {
    let el = doc.head.querySelector(selector)
    if (!el) {
        el = doc.createElement(tag)
        doc.head.appendChild(el)
    }
    for (const [key, value] of Object.entries(attrs)) el.setAttribute(key, value)
}

function removeHeadElement(doc, selector) {
    const el = doc.head.querySelector(selector)
    if (el) el.remove()
}

export function applyRouteSeo(doc, seo) {
    doc.title = seo.title
    if (seo.indexable) {
        removeHeadElement(doc, 'meta[name="robots"]')
        upsertHeadElement(doc, 'link[rel="canonical"]', 'link', { rel: 'canonical', href: seo.canonical })
    } else {
        upsertHeadElement(doc, 'meta[name="robots"]', 'meta', { name: 'robots', content: 'noindex, nofollow' })
        removeHeadElement(doc, 'link[rel="canonical"]')
    }
}
