/**
 * "1 song", "2 songs", "0 results". Pass `plural` for irregular words.
 */
export function countLabel(count, singular, plural = `${singular}s`) {
    const n = Number(count) || 0
    return `${n.toLocaleString()} ${n === 1 ? singular : plural}`
}
