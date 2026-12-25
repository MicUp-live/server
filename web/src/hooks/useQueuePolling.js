import { useEffect, useRef, useState, useCallback } from 'preact/hooks'
import { api } from '../api/client.js'

/**
 * Controller managing visibility-aware conditional queue polling.
 * Pure ES6 class for testability in Node / headless test suites.
 */
export class QueuePollingController {
    constructor(options = {}) {
        this.fetcher = options.fetcher || ((url) => api.get(url))
        this.endpoint = options.endpoint || null
        this.interval = options.interval || 4000
        this.maxInterval = options.maxInterval || 30000
        this.onData = options.onData || null
        this.onError = options.onError || null
        this.onLoading = options.onLoading || null
        this.onResponse = options.onResponse || null
        this.trackVisibility = options.trackVisibility !== false
        this.stopOn404 = options.stopOn404 !== false
        this.useSince = options.useSince !== false
        this.initialBypassCache = Boolean(options.initialBypassCache)

        this.queueVersion = null
        this.catalogRevision = null
        this._seenCatalogRevisions = new Set()
        this.currentDelay = this.interval
        this.timer = null
        this.isActive = false
        this.isDestroyed = false
        this.isPolling = false
        this._generation = 0
        this._pendingRefresh = null
        this._bypassNextCache = false

        this._onVisibilityChange = () => {
            const isHidden = typeof document !== 'undefined' ? document.hidden : false
            this.handleVisibilityChange(isHidden)
        }

        if (this.trackVisibility && typeof document !== 'undefined' && document.addEventListener) {
            document.addEventListener('visibilitychange', this._onVisibilityChange)
        }
    }

    setEndpoint(newEndpoint) {
        if (this.endpoint !== newEndpoint) {
            this.endpoint = newEndpoint
            this._generation++
            this.queueVersion = null
            this.catalogRevision = null
            this._seenCatalogRevisions.clear()
            this.currentDelay = this.interval
            if (this.isActive) {
                void this.refresh(true)
            }
        }
    }

    start(options = {}) {
        if (this.isDestroyed) return
        this.isActive = true
        this.currentDelay = this.interval
        const bypassCache = Boolean(options.bypassCache ?? this.initialBypassCache)
        if (this.isPolling) {
            this._pendingRefresh = {
                fullSync: Boolean(this._pendingRefresh?.fullSync),
                bypassCache: Boolean(this._pendingRefresh?.bypassCache || bypassCache),
            }
            return
        }
        if (bypassCache) {
            this._bypassNextCache = true
        }
        return this.poll()
    }

    stop() {
        this.isActive = false
        this._generation++
        this._pendingRefresh = null
        this._bypassNextCache = false
        if (this.timer) {
            clearTimeout(this.timer)
            this.timer = null
        }
    }

    refresh(fullSync = true, options = {}) {
        if (this.isDestroyed) return
        this.isActive = true
        if (this.timer) {
            clearTimeout(this.timer)
            this.timer = null
        }
        this._generation++
        if (fullSync) {
            this.queueVersion = null
            this.catalogRevision = null
            this._seenCatalogRevisions.clear()
        }
        this.currentDelay = this.interval
        const bypassCache = Boolean(options.bypassCache)
        if (this.isPolling) {
            this._pendingRefresh = {
                fullSync: Boolean(this._pendingRefresh?.fullSync || fullSync),
                bypassCache: Boolean(this._pendingRefresh?.bypassCache || bypassCache),
            }
            return
        }
        if (bypassCache) {
            this._bypassNextCache = true
        }
        return this.poll()
    }

    handleVisibilityChange(hidden) {
        if (!this.isActive || this.isDestroyed) return
        if (!hidden) {
            void this.refresh(true)
        }
    }

    _canPoll() {
        if (!this.isActive || this.isDestroyed || !this.endpoint || this.isPolling) {
            return false
        }
        return !(this.trackVisibility && typeof document !== 'undefined' && document.hidden)
    }

    _buildPollUrl(bypassCache = false) {
        const separator = this.endpoint.includes('?') ? '&' : '?'
        if (!this.useSince) {
            // ?since=-1 bypasses both browser max-age and CloudFront s-maxage (origin responds no-store).
            return bypassCache ? `${this.endpoint}${separator}since=-1` : this.endpoint
        }
        if (this.queueVersion === null) {
            return this.endpoint
        }
        return `${this.endpoint}${separator}since=${encodeURIComponent(this.queueVersion)}`
    }

    _isStaleGeneration(generation) {
        return !this.isActive || this.isDestroyed || generation !== this._generation
    }

    _handlePollSuccess(data) {
        this.currentDelay = this.interval
        this.onResponse?.(data)
        if (!data) return
        const hasVersion = Number.isInteger(data.queue_version)
        const nextCatalogRev = typeof data.catalog_revision === 'string' && data.catalog_revision ? data.catalog_revision : null
        // Never allow a lagging edge PoP to regress queue_version backwards.
        if (!this.useSince && hasVersion && this.queueVersion !== null && data.queue_version < this.queueVersion) {
            return
        }
        const catalogChanged = nextCatalogRev !== null && this._seenCatalogRevisions.size > 0 && !this._seenCatalogRevisions.has(nextCatalogRev)
        if (!this.useSince && !catalogChanged && hasVersion && this.queueVersion !== null && data.queue_version === this.queueVersion) {
            return
        }
        if (hasVersion && (this.queueVersion === null || data.queue_version > this.queueVersion)) {
            this.queueVersion = data.queue_version
        }
        if (nextCatalogRev !== null) {
            this.catalogRevision = nextCatalogRev
            this._seenCatalogRevisions.add(nextCatalogRev)
        }
        this.onData?.(data)
    }

    _handlePollError(err) {
        this.onError?.(err)
        if (this.stopOn404 && err?.status === 404) {
            this.stop()
            return
        }
        this.currentDelay = Math.min(this.currentDelay * 2, this.maxInterval)
    }

    _finishPoll() {
        this.isPolling = false
        const pending = this._pendingRefresh
        this._pendingRefresh = null

        if (this.isDestroyed) return
        if (!this.isActive) {
            this.onLoading?.(false)
            return
        }
        if (pending) {
            if (pending.fullSync) {
                this.queueVersion = null
                this.catalogRevision = null
                this._seenCatalogRevisions.clear()
            }
            if (pending.bypassCache) {
                this._bypassNextCache = true
            }
            void this.poll()
            if (!this.isPolling) {
                this.onLoading?.(false)
            }
            return
        }
        this.onLoading?.(false)
        const jitter = Math.random() * 500
        this.timer = setTimeout(() => this.poll(), this.currentDelay + jitter)
    }

    async poll() {
        if (!this._canPoll()) return

        this.isPolling = true
        this.onLoading?.(true)

        const generation = this._generation
        const bypassCache = this._bypassNextCache
        this._bypassNextCache = false
        const url = this._buildPollUrl(bypassCache)

        try {
            const data = await this.fetcher(url)
            if (this._isStaleGeneration(generation)) return
            this._handlePollSuccess(data)
        } catch (err) {
            if (this._isStaleGeneration(generation)) return
            this._handlePollError(err)
        } finally {
            this._finishPoll()
        }
    }

    destroy() {
        this.stop()
        this.isDestroyed = true
        if (this.trackVisibility && typeof document !== 'undefined' && document.removeEventListener) {
            document.removeEventListener('visibilitychange', this._onVisibilityChange)
        }
    }
}

/**
 * Preact Hook for shared queue polling.
 */
export function useQueuePolling(options = {}) {
    const {
        endpoint,
        enabled = true,
        interval = 4000,
        maxInterval = 30000,
        onData,
        onError,
        trackVisibility = true,
        stopOn404 = true,
        useSince = true,
        initialBypassCache = false,
    } = options

    const [data, setData] = useState(null)
    const [loading, setLoading] = useState(false)
    const [error, setError] = useState(null)
    const [queueVersion, setQueueVersion] = useState(null)

    const onDataRef = useRef(onData)
    onDataRef.current = onData
    const onErrorRef = useRef(onError)
    onErrorRef.current = onError

    const controllerRef = useRef(null)

    useEffect(() => {
        setError(null)
        setLoading(false)
        const ctrl = new QueuePollingController({
            endpoint,
            interval,
            maxInterval,
            trackVisibility,
            stopOn404,
            useSince,
            initialBypassCache,
            onResponse: () => {
                setError(null)
            },
            onData: (freshData) => {
                setError(null)
                setData(freshData)
                if (Number.isInteger(freshData?.queue_version)) {
                    setQueueVersion(freshData.queue_version)
                }
                onDataRef.current?.(freshData)
            },
            onError: (err) => {
                setError(err)
                onErrorRef.current?.(err)
            },
            onLoading: (isLoading) => {
                setLoading(isLoading)
            },
        })
        controllerRef.current = ctrl

        if (enabled && endpoint) {
            void ctrl.start()
        }

        return () => {
            ctrl.destroy()
            controllerRef.current = null
        }
    }, [endpoint, enabled, interval, maxInterval, trackVisibility, stopOn404, useSince, initialBypassCache])

    const refresh = useCallback((fullSync = true, refreshOptions) => {
        controllerRef.current?.refresh(fullSync, refreshOptions)
    }, [])

    return {
        data,
        loading,
        error,
        refresh,
        queueVersion,
        controller: controllerRef.current,
    }
}
