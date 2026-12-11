import { renderToString } from 'preact-render-to-string'
import { AppShell } from './components/AppShell'
import { Home } from './pages/Home'
import { WhyMicUp } from './pages/WhyMicUp'

// Public, indexable routes rendered to static HTML at build time (see scripts/prerender-plugin.js).
// They render as a signed-out visitor; the client swaps in the live app once auth settles.
const PAGES = {
    '/': Home,
    '/why': WhyMicUp,
}

export const PRERENDER_PATHS = Object.keys(PAGES)

export function renderPublicPage(path) {
    const Page = PAGES[path]
    return renderToString(
        <AppShell path={path}>
            <Page />
        </AppShell>,
    )
}
