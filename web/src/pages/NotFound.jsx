import { route } from 'preact-router'
import { BrandIcon } from '../components/BrandIcon'
import { Button } from '../components/ui/Button.jsx'
import '../components/Banner.css'

export function NotFound() {
    return (
        <div class="container-narrow page-empty-shell">
            <div class="page-empty-shell__brand">
                <BrandIcon size={64} />
            </div>
            <h1 class="page-empty-shell__title">
                Page Not Found
            </h1>
            <p class="page-empty-shell__desc">
                The page you're looking for doesn't exist, was moved, or the link may have expired.
            </p>
            <div class="page-empty-shell__actions">
                <Button variant="primary" onClick={() => route('/')}>
                    Back to Home
                </Button>
                <Button variant="secondary" onClick={() => window.location.assign('/docs/help/index.html')}>
                    Documentation
                </Button>
            </div>
        </div>
    )
}
