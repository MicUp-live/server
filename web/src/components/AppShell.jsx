import { Header } from './Header'
import { Toast } from './Toast'
import { ConnectionStatus } from './ConnectionStatus'

/** Chrome shared by the live app and the build-time prerendered public pages. */
export function AppShell({ path, children }) {
  return (
    <div class="app-shell">
      <ConnectionStatus />
      {!path.startsWith('/kiosk') && !path.startsWith('/stage') && <Header currentPath={path} />}
      <Toast />
      <main class="page-fade">{children}</main>
    </div>
  )
}
