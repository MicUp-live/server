import { Icon } from '../../../components/ui/index.js'
import './QueueDialogs.css'

export function ShowPolicyToggles({ settingsForm, setSettingsForm }) {
    return (
        <>
            <div class="kj-dialog-panel">
                <label class="kj-dialog-check-row">
                    <input
                        type="checkbox"
                        checked={settingsForm.allow_key_change}
                        onChange={e => setSettingsForm(prev => ({ ...prev, allow_key_change: e.target.checked }))}
                    />
                    <div>
                        <div class="kj-dialog-check-title">
                            <Icon name="music" size={14} />
                            Allow Pitch / Key Changes
                        </div>
                        <div class="kj-dialog-check-desc">
                            {settingsForm.allow_key_change
                                ? 'Enabled: Singers can request pitch key adjustments (-3♭ to +3♯ semitones) in the song request modal.'
                                : 'Disabled: Pitch adjustments are hidden on singer and kiosk request screens.'}
                        </div>
                    </div>
                </label>
            </div>

            <div class="kj-dialog-panel">
                <label class="kj-dialog-check-row">
                    <input
                        type="checkbox"
                        checked={!!settingsForm.allow_write_ins}
                        onChange={e => setSettingsForm(prev => ({ ...prev, allow_write_ins: e.target.checked }))}
                    />
                    <div>
                        <div class="kj-dialog-check-title">
                            <Icon name="edit" size={14} />
                            Allow Custom Write-In Requests
                        </div>
                        <div class="kj-dialog-check-desc">
                            {settingsForm.allow_write_ins
                                ? 'Enabled: Singers can request songs not in your catalog by typing an Artist & Title.'
                                : 'Disabled: Singers can only request tracks from your imported songbook.'}
                            {settingsForm.allow_write_ins && settingsForm.auto_accept && (
                                <span role="note">
                                    {' '}Tip: Avoid pairing Auto-Accept with Write-Ins—unreviewed custom text goes straight onto the stage screen.
                                </span>
                            )}
                        </div>
                    </div>
                </label>
            </div>

            <div class="kj-dialog-panel">
                <label htmlFor="policy-allow-song-replacement" class="kj-dialog-check-row">
                    <input
                        id="policy-allow-song-replacement"
                        type="checkbox"
                        aria-label="Allow Pre-Call Song Changes"
                        checked={!!settingsForm.allow_song_replacement}
                        onChange={e => setSettingsForm(prev => ({ ...prev, allow_song_replacement: e.target.checked }))}
                    />
                    <div>
                        <div class="kj-dialog-check-title">
                            <Icon name="refresh" size={14} />
                            Allow Pre-Call Song Changes
                        </div>
                        <div class="kj-dialog-check-desc">
                            {settingsForm.allow_song_replacement
                                ? 'Enabled: Singers can swap their queued song before being called to stage while keeping their spot.'
                                : 'Disabled: Only you can change a queued song after submission.'}
                        </div>
                    </div>
                </label>
            </div>
        </>
    )
}
