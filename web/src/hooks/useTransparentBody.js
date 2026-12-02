import { useEffect } from 'preact/hooks'

const TRANSPARENT_CLASS = 'obs-transparent'

/**
 * Toggles transparent canvas styling on `<html>` / `<body>` for OBS Browser Sources.
 * Safe in headless/SSR test environments where `document.documentElement` may be stubbed.
 */
export function useTransparentBody(enabled) {
    useEffect(() => {
        if (!enabled || typeof document === 'undefined') return undefined
        const root = document.documentElement
        const body = document.body
        root?.classList?.add?.(TRANSPARENT_CLASS)
        body?.classList?.add?.(TRANSPARENT_CLASS)
        return () => {
            root?.classList?.remove?.(TRANSPARENT_CLASS)
            body?.classList?.remove?.(TRANSPARENT_CLASS)
        }
    }, [enabled])
}
