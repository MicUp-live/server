import { Icon } from '../../ui/Icon.jsx'
import { Button } from '../../ui/Button.jsx'
import { showToast } from '../../Toast.jsx'

export function ImportSourcePicker({
    songbookId = '',
    importMode = 'folder',
    onSelectMode,
    folderInputRef,
    spreadsheetInputRef,
    onFolderSelect,
    onFolderDrop,
    onSpreadsheetFile,
    onOpenHosterKey,
    onCancel,
}) {
    const handleDropzoneKeyDown = (e, ref) => {
        if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault()
            ref.current?.click()
        }
    }

    const baseUrl = `${typeof window !== 'undefined' ? window.location.origin : 'https://micup.live'}/api/v1`

    const copyText = (value, label) => {
        if (!value || !navigator.clipboard?.writeText) {
            showToast(`Copy ${label} manually`, 'error')
            return
        }
        navigator.clipboard.writeText(value)
            .then(() => showToast(`Copied ${label}!`))
            .catch(() => showToast(`Failed to copy ${label}`, 'error'))
    }

    return (
        <div>
            {/* Segmented Mode Switcher */}
            <div class="assistant-mode-tabs" role="group" aria-label="Import source type">
                <button
                    type="button"
                    aria-pressed={importMode === 'folder'}
                    class={`assistant-mode-tab ${importMode === 'folder' ? 'assistant-mode-tab--active' : ''}`}
                    onClick={() => onSelectMode('folder')}
                >
                    <Icon name="folder" size={16} />
                    <span>Folder Scan</span>
                </button>
                <button
                    type="button"
                    aria-pressed={importMode === 'spreadsheet'}
                    class={`assistant-mode-tab ${importMode === 'spreadsheet' ? 'assistant-mode-tab--active' : ''}`}
                    onClick={() => onSelectMode('spreadsheet')}
                >
                    <Icon name="fileText" size={16} />
                    <span>CSV / OpenKJ</span>
                </button>
                <button
                    type="button"
                    aria-pressed={importMode === 'hoster'}
                    class={`assistant-mode-tab ${importMode === 'hoster' ? 'assistant-mode-tab--active' : ''}`}
                    onClick={() => onSelectMode('hoster')}
                >
                    <Icon name="refresh" size={16} />
                    <span>MicUp Hoster</span>
                </button>
            </div>

            {importMode === 'folder' && (
                <div>
                    <div
                        class="assistant-dropzone"
                        role="button"
                        tabIndex={0}
                        onDragOver={(e) => e.preventDefault()}
                        onDrop={onFolderDrop}
                        onClick={() => folderInputRef.current?.click()}
                        onKeyDown={(e) => handleDropzoneKeyDown(e, folderInputRef)}
                    >
                        <Icon name="folder" size={32} class="assistant-dropzone-icon" />
                        <p class="assistant-dropzone-title">Select karaoke folder</p>
                        <p class="assistant-dropzone-hint">
                            Drop a folder here or <span class="assistant-dropzone-link">browse your device</span>
                        </p>
                    </div>
                    <input
                        type="file"
                        ref={folderInputRef}
                        webkitdirectory
                        directory
                        multiple
                        onChange={onFolderSelect}
                        class="assistant-hidden-input"
                    />

                    <div class="assistant-trust-strip">
                        <Icon name="shield" size={16} />
                        <span>
                            <strong>100% private &amp; local:</strong> reads file names only. Audio files never leave your device.
                        </span>
                    </div>

                    <details class="assistant-disclosure">
                        <summary>How does local folder scanning work?</summary>
                        <div class="assistant-disclosure-body">
                            <p>
                                MicUp only scans <strong>file names</strong> (e.g. <em>Artist - Title.mp3</em>) to build your catalog index.
                            </p>
                            <p>
                                Your browser may show a standard prompt asking to &ldquo;upload files&rdquo; &mdash; clicking <strong>Upload</strong> only grants permission to read file names. No audio or video data is ever uploaded.
                            </p>
                        </div>
                    </details>
                </div>
            )}

            {importMode === 'spreadsheet' && (
                <div>
                    <div
                        class="assistant-dropzone"
                        role="button"
                        tabIndex={0}
                        onDragOver={(e) => e.preventDefault()}
                        onDrop={(e) => {
                            e.preventDefault()
                            if (e.dataTransfer.files?.[0]) onSpreadsheetFile(e.dataTransfer.files[0])
                        }}
                        onClick={() => spreadsheetInputRef.current?.click()}
                        onKeyDown={(e) => handleDropzoneKeyDown(e, spreadsheetInputRef)}
                    >
                        <Icon name="upload" size={32} class="assistant-dropzone-icon" />
                        <p class="assistant-dropzone-title">Choose catalog file</p>
                        <p class="assistant-dropzone-hint">
                            Drop a file here or <span class="assistant-dropzone-link">browse (.csv, .tsv, .txt, .xml)</span>
                        </p>
                        <p class="assistant-dropzone-formats">
                            Delimited spreadsheets (CSV, TSV, TXT, OpenKJ) or VirtualDJ database.xml
                        </p>
                    </div>
                    <input
                        type="file"
                        ref={spreadsheetInputRef}
                        accept=".tsv,.csv,.txt,.sbdb,.xml"
                        onChange={(e) => {
                            if (e.target.files?.[0]) onSpreadsheetFile(e.target.files[0])
                        }}
                        class="assistant-hidden-input"
                    />

                    <details class="assistant-disclosure">
                        <summary>Where to find VirtualDJ database.xml</summary>
                        <div class="assistant-disclosure-body">
                            <p>
                                <strong>Windows:</strong> <code>Documents\VirtualDJ\database.xml</code>
                            </p>
                            <p>
                                <strong>Mac:</strong> <code>~/Library/Application Support/VirtualDJ/database.xml</code>
                            </p>
                        </div>
                    </details>
                </div>
            )}

            {importMode === 'hoster' && (
                <div class="assistant-hoster-panel">
                    <div class="assistant-hoster-panel__head">
                        <Icon name="key" size={24} class="assistant-dropzone-icon" />
                        <div>
                            <h4 class="assistant-hoster-panel__title">Sync via MicUp Hoster (Desktop)</h4>
                            <p class="assistant-hoster-panel__desc">
                                Push your local karaoke library with private file locations directly from MicUp Hoster, or pull this songbook onto a secondary booth laptop with path-prefix remapping.
                            </p>
                        </div>
                    </div>

                    <ol class="assistant-hoster-steps">
                        <li>
                            Generate a <strong>Connect MicUp Hoster (Desktop)</strong> token with all 6 required scopes (<code>events</code>, <code>requests</code>, and <code>catalogs</code> read/write).
                        </li>
                        <li>
                            Paste the API Base URL and token into <strong>MicUp Hoster → Settings → Cloud Sync</strong>.
                        </li>
                        <li>
                            Choose this songbook in Hoster and click <strong>Push Local Library</strong> or <strong>Pull Cloud Songbook</strong>.
                        </li>
                    </ol>

                    <div class="assistant-hoster-meta">
                        <div class="assistant-hoster-copy-row">
                            <span><strong>API Base URL:</strong> <code>{baseUrl}</code></span>
                            <Button type="button" variant="secondary" size="sm" icon="copy" onClick={() => copyText(baseUrl, 'API Base URL')}>
                                Copy
                            </Button>
                        </div>
                        {songbookId && (
                            <div class="assistant-hoster-copy-row">
                                <span><strong>Songbook ID:</strong> <code>{songbookId}</code></span>
                                <Button type="button" variant="secondary" size="sm" icon="copy" onClick={() => copyText(songbookId, 'Songbook ID')}>
                                    Copy
                                </Button>
                            </div>
                        )}
                    </div>

                    <div class="assistant-hoster-cta">
                        <Button type="button" variant="primary" onClick={onOpenHosterKey}>
                            <Icon name="key" size={16} />
                            <span>Connect MicUp Hoster (Desktop)</span>
                        </Button>
                    </div>
                </div>
            )}

            <div class="assistant-source-footer">
                <Button type="button" variant="secondary" onClick={onCancel}>
                    Back to Songbooks
                </Button>
            </div>
        </div>
    )
}
