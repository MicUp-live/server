import { useEffect } from 'preact/hooks'
import { BrandIcon } from '../components/BrandIcon'
import '../components/Banner.css'

const HELP_PAGES = new Set([
    'quickstart',
    'kj-guide',
    'catalogs',
    'collaboration',
    'openkj',
    'virtualdj',
    'developer-api',
    'stage-kiosk',
    'obs-studio',
    'singers',
    'faq',
    'first-visit-and-account',
    'doors-open',
    'queue-lifecycle',
    'show-policies',
    'fair-priority-rotation',
    'round-robin-and-admission',
    'host-reorder-and-reconnection',
    'kiosk-patron-session',
    'favorites-and-edge-cases',
    'songbook-catalog-management',
    'songbook-import-management',
    'account-privacy',
])

function resolveHelpTarget(section) {
    const hash = typeof window !== 'undefined' ? window.location.hash.replace('#', '') : ''
    const raw = (section || hash || '').trim()
    if (HELP_PAGES.has(raw)) return `/docs/help/${raw}.html`
    return '/docs/help/index.html'
}

export function Docs({ section }) {
    const targetUrl = resolveHelpTarget(section)

    useEffect(() => {
        if (typeof window !== 'undefined') {
            window.location.replace(targetUrl)
        }
    }, [targetUrl])

    return (
        <div class="container-narrow page-empty-shell">
            <div class="page-empty-shell__brand">
                <BrandIcon size={56} />
            </div>
            <h1 class="page-empty-shell__title">Opening MicUp Help Center…</h1>
            <p class="page-empty-shell__desc">
                Documentation and visual walkthroughs now live in the unified multi-page Help Center.
            </p>
            <div class="page-empty-shell__actions">
                <a class="btn btn-primary" href={targetUrl} data-native>
                    Open Help Center →
                </a>
            </div>
        </div>
    )
}
