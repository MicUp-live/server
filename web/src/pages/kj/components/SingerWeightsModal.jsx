import { useState, useEffect, useMemo, useId } from 'preact/hooks'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import './QueueDialogs.css'

export const MIN_SINGER_WEIGHT = -10
export const MAX_SINGER_WEIGHT = 10

export function normalizeSingerKey(name) {
    return (name || '').trim().toLowerCase()
}

export function clampSingerWeight(value) {
    const n = Number.isFinite(value) ? Math.trunc(value) : 0
    if (n < MIN_SINGER_WEIGHT) return MIN_SINGER_WEIGHT
    if (n > MAX_SINGER_WEIGHT) return MAX_SINGER_WEIGHT
    return n
}

export function sanitizeSingerWeightsPayload(weights) {
    const clean = {}
    for (const [rawKey, rawVal] of Object.entries(weights || {})) {
        const key = normalizeSingerKey(rawKey)
        const val = clampSingerWeight(rawVal)
        if (key && val !== 0) {
            clean[key] = val
        }
    }
    return clean
}

function formatWeightLabel(weight) {
    if (weight > 0) return `VIP +${weight}`
    if (weight < 0) return `Cooldown ${weight}`
    return 'Normal (0)'
}

function addDisplayEntry(displayByKey, key, displayName) {
    if (!key || displayByKey.has(key)) return
    displayByKey.set(key, displayName)
}

function buildSingerDisplayMap(requests, extraNames, initialOrderWeights, draftWeights) {
    const displayByKey = new Map()
    for (const req of requests) {
        const raw = (req?.singer_name || '').trim()
        addDisplayEntry(displayByKey, normalizeSingerKey(raw), raw)
    }
    for (const [key, display] of Object.entries(extraNames)) {
        addDisplayEntry(displayByKey, key, display)
    }
    for (const key of Object.keys(initialOrderWeights)) {
        addDisplayEntry(displayByKey, key, key)
    }
    for (const key of Object.keys(draftWeights)) {
        addDisplayEntry(displayByKey, key, key)
    }
    return displayByKey
}

function compareSingerRows(a, b) {
    if (a.isFocused !== b.isFocused) return a.isFocused ? -1 : 1
    if (a.isAdded !== b.isAdded) return a.isAdded ? -1 : 1
    const aWeighted = a.initialWeight !== 0
    const bWeighted = b.initialWeight !== 0
    if (aWeighted !== bWeighted) return aWeighted ? -1 : 1
    const absDiff = Math.abs(b.initialWeight) - Math.abs(a.initialWeight)
    if (absDiff !== 0) return absDiff
    return a.displayName.localeCompare(b.displayName)
}

function weightSignClass(weight) {
    if (weight > 0) return ' is-pos'
    if (weight < 0) return ' is-neg'
    return ''
}

export function SingerWeightsModal({
    isOpen,
    onClose,
    currentEvent,
    requests = [],
    initialSinger = '',
    onSaveSingerWeights,
    savingWeights = false,
}) {
    const formId = useId()
    const [draftWeights, setDraftWeights] = useState({})
    const [initialOrderWeights, setInitialOrderWeights] = useState({})
    const [extraNames, setExtraNames] = useState({})
    const [newSingerName, setNewSingerName] = useState('')
    const [newSingerWeight, setNewSingerWeight] = useState(3)
    const [addError, setAddError] = useState('')

    useEffect(() => {
        if (!isOpen) return
        const seeded = sanitizeSingerWeightsPayload(currentEvent?.singer_weights)
        setDraftWeights(seeded)
        setInitialOrderWeights(seeded)
        const initialKey = normalizeSingerKey(initialSinger)
        setExtraNames(initialKey ? { [initialKey]: initialSinger.trim() } : {})
        setNewSingerName('')
        setNewSingerWeight(3)
        setAddError('')
    }, [isOpen, currentEvent?.id, currentEvent?.singer_weights, initialSinger])

    const singerRows = useMemo(() => {
        const displayByKey = buildSingerDisplayMap(
            requests,
            extraNames,
            initialOrderWeights,
            draftWeights,
        )
        const focusKey = normalizeSingerKey(initialSinger)
        return Array.from(displayByKey.entries())
            .map(([key, displayName]) => ({
                key,
                displayName,
                weight: clampSingerWeight(draftWeights[key] || 0),
                initialWeight: clampSingerWeight(initialOrderWeights[key] || 0),
                isFocused: focusKey !== '' && key === focusKey,
                isAdded: Object.prototype.hasOwnProperty.call(extraNames, key) && key !== focusKey,
            }))
            .sort(compareSingerRows)
    }, [requests, extraNames, initialOrderWeights, draftWeights, initialSinger])

    if (!isOpen) return null

    const adjustWeight = (key, delta) => {
        setDraftWeights(prev => {
            const nextVal = clampSingerWeight((prev[key] || 0) + delta)
            const next = { ...prev }
            if (nextVal === 0) {
                delete next[key]
            } else {
                next[key] = nextVal
            }
            return next
        })
    }

    const resetWeight = (key) => {
        setDraftWeights(prev => {
            const next = { ...prev }
            delete next[key]
            return next
        })
    }

    const handleAddSinger = () => {
        const trimmed = newSingerName.trim()
        const key = normalizeSingerKey(trimmed)
        if (!key) {
            setAddError('Enter a singer name to add a weight.')
            return
        }
        setAddError('')
        setExtraNames(prev => ({ ...prev, [key]: trimmed }))
        const weight = clampSingerWeight(newSingerWeight)
        setDraftWeights(prev => {
            const next = { ...prev }
            if (weight === 0) {
                delete next[key]
            } else {
                next[key] = weight
            }
            return next
        })
        setNewSingerName('')
    }

    const handleClearAll = () => {
        setDraftWeights({})
    }

    const handleSubmit = async (e) => {
        e.preventDefault()
        const payload = sanitizeSingerWeightsPayload(draftWeights)
        const ok = await onSaveSingerWeights(payload)
        if (ok) {
            onClose()
        }
    }

    const activeWeightCount = Object.keys(sanitizeSingerWeightsPayload(draftWeights)).length

    return (
        <Sheet
            open
            size="md"
            title="Private Singer Weights"
            labelledBy="singer-weights-title"
            closeLabel="Close singer weights modal"
            onClose={onClose}
            footer={
                <div class="kj-footer-split">
                    <div>
                        {activeWeightCount > 0 && (
                            <Button
                                type="button"
                                variant="danger"
                                size="sm"
                                onClick={handleClearAll}
                            >
                                Clear All ({activeWeightCount})
                            </Button>
                        )}
                    </div>
                    <div class="kj-footer-actions">
                        <Button type="button" variant="secondary" onClick={onClose}>
                            Cancel
                        </Button>
                        <Button type="submit" form={formId} variant="main" disabled={savingWeights}>
                            {savingWeights ? 'Saving...' : 'Save Weights'}
                        </Button>
                    </div>
                </div>
            }
        >
            <form
                id={formId}
                class="kj-dialog-stack"
                onSubmit={handleSubmit}
                aria-labelledby="singer-weights-title"
            >
                <div class="kj-dialog-panel">
                    <div class="kj-dialog-check-desc kj-dialog-check-desc--flush">
                        <strong class="kj-dialog-check-title">
                            <Icon name="lock" size={14} />
                            Private to host
                        </strong>{' '}
                        — never shown to singers or on the stage TV.
                        Positive values (<code>+1</code> to <code>+10</code>) gently boost VIPs; negative values (<code>-1</code> to <code>-10</code>) quietly cool down singers within their cycle without breaking the 3-song stage lock.
                    </div>
                </div>

                <div>
                    <label htmlFor="singer-weight-name" class="kj-dialog-label">
                        Add or pre-set a singer
                    </label>
                    <div class="kj-weights-add-row">
                        <input
                            id="singer-weight-name"
                            name="new_singer_name"
                            type="text"
                            class={`kj-dialog-input${addError ? ' has-error' : ''}`}
                            value={newSingerName}
                            onInput={e => {
                                setNewSingerName(e.currentTarget.value)
                                if (addError) setAddError('')
                            }}
                            onKeyDown={e => {
                                if (e.key === 'Enter' && !e.isComposing) {
                                    e.preventDefault()
                                    handleAddSinger()
                                }
                            }}
                            placeholder="Singer name (e.g. Birthday Sarah)"
                            maxLength={60}
                            aria-describedby="singer-weight-help"
                            aria-invalid={addError ? 'true' : undefined}
                        />
                        <div class="kj-weights-stepper">
                            <Button
                                type="button"
                                variant="secondary"
                                size="sm"
                                onClick={() => setNewSingerWeight(w => clampSingerWeight(w - 1))}
                                disabled={newSingerWeight <= MIN_SINGER_WEIGHT}
                                aria-label="Decrease new singer weight"
                            >
                                −
                            </Button>
                            <span class={`kj-weights-val${weightSignClass(newSingerWeight)}`}>
                                {newSingerWeight > 0 ? `+${newSingerWeight}` : newSingerWeight}
                            </span>
                            <Button
                                type="button"
                                variant="secondary"
                                size="sm"
                                onClick={() => setNewSingerWeight(w => clampSingerWeight(w + 1))}
                                disabled={newSingerWeight >= MAX_SINGER_WEIGHT}
                                aria-label="Increase new singer weight"
                            >
                                +
                            </Button>
                        </div>
                        <Button type="button" variant="secondary" size="sm" onClick={handleAddSinger}>
                            Add
                        </Button>
                    </div>
                    <div
                        id="singer-weight-help"
                        role="status"
                        aria-live="polite"
                        class={`kj-weights-help${addError ? ' has-error' : ''}`}
                    >
                        {addError || 'Matched by singer name (case-insensitive). Takes effect on future queue placements.'}
                    </div>
                </div>

                {singerRows.length === 0 ? (
                    <div class="kj-weights-empty">
                        No singers in tonight's show yet. Add a singer above to pre-set a VIP boost.
                    </div>
                ) : (
                    <div class="kj-dialog-stack kj-dialog-stack--xs">
                        {singerRows.map(row => {
                            const signCls = weightSignClass(row.weight)
                            return (
                                <div key={row.key} class={`kj-weights-row${row.isFocused ? ' is-focused' : ''}`}>
                                    <div class="kj-weights-row__meta">
                                        <div class="kj-weights-row__name">{row.displayName}</div>
                                        <div class={`kj-weights-row__label${signCls}`}>
                                            {formatWeightLabel(row.weight)}
                                        </div>
                                    </div>
                                    <div class="kj-weights-stepper">
                                        <Button
                                            type="button"
                                            variant="secondary"
                                            size="sm"
                                            onClick={() => adjustWeight(row.key, -1)}
                                            disabled={row.weight <= MIN_SINGER_WEIGHT}
                                            aria-label={`Decrease weight for ${row.displayName}`}
                                        >
                                            −
                                        </Button>
                                        <span class={`kj-weights-val${signCls}`}>
                                            {row.weight > 0 ? `+${row.weight}` : row.weight}
                                        </span>
                                        <Button
                                            type="button"
                                            variant="secondary"
                                            size="sm"
                                            onClick={() => adjustWeight(row.key, 1)}
                                            disabled={row.weight >= MAX_SINGER_WEIGHT}
                                            aria-label={`Increase weight for ${row.displayName}`}
                                        >
                                            +
                                        </Button>
                                        {row.weight !== 0 && (
                                            <Button
                                                type="button"
                                                variant="secondary"
                                                size="sm"
                                                onClick={() => resetWeight(row.key)}
                                                aria-label={`Reset weight for ${row.displayName} to 0`}
                                                title="Reset to 0"
                                            >
                                                Reset
                                            </Button>
                                        )}
                                    </div>
                                </div>
                            )
                        })}
                    </div>
                )}
            </form>
        </Sheet>
    )
}
