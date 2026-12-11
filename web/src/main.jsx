import { render } from 'preact'
import './styles/global.css'
import { App } from './app'
import { registerServiceWorker } from './utils/notifications'
import { mountApp } from './utils/prerenderMount'

if (typeof window !== 'undefined') {
    registerServiceWorker().catch(() => {})
}

mountApp(document, document.getElementById('app'), (container, onReady) => {
    render(<App onReady={onReady} />, container)
})
