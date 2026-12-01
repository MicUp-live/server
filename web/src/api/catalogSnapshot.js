async function loadSnapshotPages(api, path, query) {
    const params = new URLSearchParams(query)
    params.set('include_overrides', 'true')
    const snapshot = await api.get(`${path}?${params}`)
    if (!Array.isArray(snapshot?.overrides)) {
        throw new Error('Could not load a complete catalog snapshot. Try again.')
    }

    const overrides = [...snapshot.overrides]
    let offset = snapshot.next_override_offset
    while (offset !== undefined) {
        if (!Number.isInteger(offset) || offset !== overrides.length || offset <= 0 || !snapshot.snapshot_revision) {
            throw new Error('Could not continue loading the catalog snapshot. Try again.')
        }
        params.set('override_offset', String(offset))
        params.set('snapshot_revision', snapshot.snapshot_revision)
        const page = await api.get(`${path}?${params}`)
        if (page?.snapshot_revision !== snapshot.snapshot_revision || !Array.isArray(page.overrides) || !page.overrides.length) {
            throw new Error('Could not continue loading the catalog snapshot. Try again.')
        }
        for (const override of page.overrides) overrides.push(override)
        offset = page.next_override_offset
    }
    return { ...snapshot, overrides }
}

export async function fetchCatalogSnapshot(api, path, query = '') {
    try {
        return await loadSnapshotPages(api, path, query)
    } catch (error) {
        if (error.status !== 409) throw error
        return loadSnapshotPages(api, path, query)
    }
}
