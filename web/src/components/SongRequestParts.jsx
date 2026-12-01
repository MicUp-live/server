import { Spinner } from './Spinner'
import { Icon } from './ui/Icon.jsx'
import { formatKeyPitchLabel } from './songRequestHelpers'
import './SingerDialogs.css'

const KEY_OPTIONS = [
    { value: -3, label: '-3 ♭' },
    { value: -2, label: '-2 ♭' },
    { value: -1, label: '-1 ♭' },
    { value: 0, label: 'Standard' },
    { value: 1, label: '+1 ♯' },
    { value: 2, label: '+2 ♯' },
    { value: 3, label: '+3 ♯' },
]

export function renderSubmitButtonContent({ resolvingCode, submitting, statusInfo, cooldownRemaining }) {
    if (resolvingCode) return <Spinner size="sm" label="Connecting..." inline />
    if (submitting) return <Spinner size="sm" label="Sending..." inline />
    if (statusInfo.isPaused || statusInfo.isEnded) return statusInfo.submitButtonLabel
    if (cooldownRemaining > 0) {
        return (
            <>
                <Icon name="clock" size={14} />
                <span>Wait {cooldownRemaining}s</span>
            </>
        )
    }
    return 'Send Request'
}

export function SongFavoriteBar({ isWriteIn, isFav, keyChange, onToggleFavorite }) {
    if (isWriteIn) return null
    return (
        <div class="singer-fav-bar">
            <button
                type="button"
                class={`singer-fav-pill${isFav ? ' is-fav' : ''}`}
                onClick={onToggleFavorite}
                aria-pressed={isFav}
                title={isFav ? 'Remove from Favorites' : 'Save to Favorites'}
            >
                <span>{isFav ? '★ Favorited Track' : '☆ Save to Favorites'}</span>
                {isFav && keyChange !== 0 && (
                    <span>
                        ({keyChange > 0 ? `+${keyChange}♯` : `${keyChange}♭`})
                    </span>
                )}
            </button>
        </div>
    )
}

export function KeyPitchSelector({ allowKeyChange, keyChange, onSelectKey }) {
    if (!allowKeyChange) return null
    return (
        <fieldset aria-labelledby="request-key-pitch-label" class="singer-pitch-fieldset">
            <div class="singer-dialog-label-row">
                <span id="request-key-pitch-label" class="singer-dialog-label">
                    Key Pitch Adjustment
                </span>
                <span class={`singer-pitch-status${keyChange !== 0 ? ' is-shifted' : ''}`}>
                    {formatKeyPitchLabel(keyChange)}
                </span>
            </div>
            <div class="singer-pitch-grid">
                {KEY_OPTIONS.map(opt => (
                    <button
                        key={opt.value}
                        type="button"
                        class={`singer-pitch-btn${keyChange === opt.value ? ` is-selected${opt.value === 0 ? ' is-standard' : ''}` : ''}`}
                        aria-pressed={keyChange === opt.value}
                        onClick={() => onSelectKey(opt.value)}
                    >
                        {opt.label}
                    </button>
                ))}
            </div>
        </fieldset>
    )
}
