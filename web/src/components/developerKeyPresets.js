export const ALL_DEVELOPER_SCOPES = [
    { id: 'events:read', label: 'events:read', desc: 'List shows and read event metadata' },
    { id: 'events:write', label: 'events:write', desc: 'Create, pause, resume, restart, and update shows' },
    { id: 'requests:read', label: 'requests:read', desc: 'Poll live host queue and pending requests' },
    { id: 'requests:write', label: 'requests:write', desc: 'Accept, call up next, complete, reorder, and defer requests' },
    { id: 'catalogs:read', label: 'catalogs:read', desc: 'List songbooks, read import status, and pull songs with file paths' },
    { id: 'catalogs:write', label: 'catalogs:write', desc: 'Push local library imports and edit songbook tracks' },
]

export const HOSTER_PAT_SCOPES = [
    'events:read',
    'events:write',
    'requests:read',
    'requests:write',
    'catalogs:read',
    'catalogs:write',
]

export const PAT_PRESETS = [
    {
        id: 'hoster',
        title: 'Connect MicUp Hoster (Desktop)',
        defaultName: 'MicUp Hoster (Desktop)',
        desc: 'All scopes needed for desktop library push/pull, show controls, and live queue sync.',
        scopes: HOSTER_PAT_SCOPES,
    },
    {
        id: 'queue',
        title: 'Queue & Show Intake (Default)',
        defaultName: 'Queue Controller',
        desc: 'Least-privilege live queue polling and status updates only (no catalog writes).',
        scopes: ['events:read', 'requests:read', 'requests:write'],
    },
    {
        id: 'catalog_pull',
        title: 'Secondary Booth Pull (Read-Only)',
        defaultName: 'Booth Laptop Pull',
        desc: 'Read shows and pull songbook catalogs with host file locations.',
        scopes: ['events:read', 'catalogs:read'],
    },
]

export function getPresetById(presetId) {
    return PAT_PRESETS.find((p) => p.id === presetId) || PAT_PRESETS[0]
}

export function formatImportJobSummary(job) {
    if (!job) return null
    const statusMap = {
        completed: { label: 'Completed', tone: 'success' },
        failed: { label: 'Failed', tone: 'error' },
        processing: { label: 'In progress', tone: 'info' },
        queued: { label: 'Queued', tone: 'info' },
        pending: { label: 'Awaiting upload', tone: 'neutral' },
    }
    const meta = statusMap[job.status] || { label: job.status || 'Unknown', tone: 'neutral' }
    const rawTs = job.completed_at && !String(job.completed_at).startsWith('0001-01-01')
        ? job.completed_at
        : (job.updated_at || job.created_at || '')
    const validTs = rawTs && !String(rawTs).startsWith('0001-01-01') ? rawTs : ''
    let formattedTime = ''
    if (validTs) {
        try {
            formattedTime = new Date(validTs).toLocaleString(undefined, {
                month: 'short',
                day: 'numeric',
                year: 'numeric',
                hour: 'numeric',
                minute: '2-digit',
            })
        } catch {
            formattedTime = validTs
        }
    }
    return {
        ...meta,
        isoTime: validTs,
        formattedTime,
        processedSongs: Number(job.processed_songs || 0),
        totalSongs: Number(job.total_songs || 0),
        error: job.error || '',
    }
}
