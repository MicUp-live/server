import Router from 'preact-router'
import { useEffect, useState } from 'preact/hooks'
import { Header } from './components/Header'
import { Toast } from './components/Toast'
import { ConnectionStatus } from './components/ConnectionStatus'
import { Spinner } from './components/Spinner'
import { KjAuthGate } from './components/KjAuthGate'
import { Login } from './pages/Login'
import { Songbooks } from './pages/kj/Songbooks'
import { LiveQueue } from './pages/kj/LiveQueue'
import { Home } from './pages/Home'
import { PublicBook } from './pages/singer/PublicBook'
import { Stage } from './pages/Stage'
import { Kiosk } from './pages/Kiosk'
import { VerifyEmail } from './pages/VerifyEmail'
import { ResetPassword } from './pages/ResetPassword'
import { AcceptInvitation } from './pages/AcceptInvitation'
import { Docs } from './pages/Docs'
import { OverlayNowPlaying } from './pages/overlays/OverlayNowPlaying'
import { OverlayTicker } from './pages/overlays/OverlayTicker'
import { OverlayAlerts } from './pages/overlays/OverlayAlerts'
import { WhyMicUp } from './pages/WhyMicUp'
import { Favorites } from './pages/Favorites'
import { NotFound } from './pages/NotFound'
import { loading, restoreSession } from './auth/store'

function isOverlayRoute(url) {
  return url.startsWith('/overlay/')
}

function isStageRoute(url) {
  return url.startsWith('/stage')
}

function isKioskRoute(url) {
  return url.startsWith('/kiosk')
}

function isDockRoute(url) {
  const query = (url.split('?')[1] || '').split('#')[0]
  return /(?:^|&)dock=1(?:&|$)/.test(query)
}

function isPublicDisplayRoute(url) {
  return isOverlayRoute(url) || isStageRoute(url)
}

function HostQueue({ id, event_id, songbook_id, dockMode = false }) {
  const targetId = id || event_id || songbook_id || ''
  return <KjAuthGate><LiveQueue key={targetId} id={targetId} dockMode={dockMode} /></KjAuthGate>
}

export function App() {
  const [path, setPath] = useState(() => `${window.location.pathname || '/'}${window.location.search || ''}`)
  const publicDisplay = isPublicDisplayRoute(path)

  useEffect(() => {
    if (!publicDisplay && loading.value) {
      void restoreSession()
    }
  }, [publicDisplay])

  if (!publicDisplay && loading.value) {
    return (
      <div class="app-loading">
        <Spinner size="lg" label="Loading..." />
      </div>
    )
  }

  const overlayRoute = isOverlayRoute(path)
  const dockRoute = isDockRoute(path)
  const hideHeader = isKioskRoute(path) || isStageRoute(path) || overlayRoute || dockRoute

  return (
    <div class="app-shell">
      {!overlayRoute && <ConnectionStatus />}
      {!hideHeader && <Header currentPath={path} />}
      {!overlayRoute && <Toast />}
      <main class="page-fade">
        <Router onChange={event => setPath(event.url)}>
          <Home path="/" />
          <PublicBook path="/e/:code" />
          <PublicBook path="/event/:eventId" eventMode={true} />
          <PublicBook path="/book/:id" />
          <Stage path="/stage/event/:id" />
          <Stage path="/stage/:id" />
          <OverlayNowPlaying path="/overlay/:eventId/now-playing" />
          <OverlayTicker path="/overlay/:eventId/ticker" />
          <OverlayAlerts path="/overlay/:eventId/alerts" />
          <Kiosk path="/kiosk/event/:id" />
          <Kiosk path="/kiosk/:code" />
          <Login path="/login" />
          <VerifyEmail path="/verify-email" />
          <ResetPassword path="/reset-password" />
          <AcceptInvitation path="/invitations/accept" />
          <Docs path="/docs" />
          <Docs path="/docs/:section" />
          <WhyMicUp path="/why" />
          <Favorites path="/favorites" />
          <KjAuthGate path="/kj/songbooks"><Songbooks /></KjAuthGate>
          <HostQueue path="/kj/queue" dockMode={dockRoute} />
          <HostQueue path="/kj/queue/:id" dockMode={dockRoute} />
          <HostQueue path="/kj/queue/event/:id" dockMode={dockRoute} />
          <NotFound default />
        </Router>
      </main>
    </div>
  )
}
