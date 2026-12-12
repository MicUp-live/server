/**
 * Canonical queue status vocabulary shared by the host, Stage TV, and singer
 * surfaces. Import labels from here instead of hard-coding status strings.
 *
 * Backend request statuses: pending, accepted, up_next, completed, rejected,
 * cancelled, archived (still waiting when a clearing restart began a new show
 * session; never performed). `up_next` means the host has called the singer to the stage; the
 * backend has no separate "singing" state, so a called request is shown as
 * ON STAGE everywhere.
 */

export const STATUS = Object.freeze({
    pending: Object.freeze({ key: 'pending', label: 'PENDING', tone: 'neutral' }),
    waiting: Object.freeze({ key: 'waiting', label: 'IN LINE', tone: 'neutral' }),
    ondeck: Object.freeze({ key: 'ondeck', label: 'ON DECK', tone: 'chorus' }),
    onstage: Object.freeze({ key: 'onstage', label: 'ON STAGE', tone: 'accent' }),
    done: Object.freeze({ key: 'done', label: 'DONE', tone: 'success' }),
    declined: Object.freeze({ key: 'declined', label: 'DECLINED', tone: 'error' }),
    cancelled: Object.freeze({ key: 'cancelled', label: 'CANCELLED', tone: 'neutral' }),
    archived: Object.freeze({ key: 'archived', label: 'ARCHIVED', tone: 'neutral' }),
})

/** Heading used on the Stage TV for the singer currently on stage. */
export const STAGE_HEADING = Object.freeze({
    current: 'ON STAGE',
    next: 'UP NEXT',
    empty: 'WAITING FOR SINGERS',
    idle: 'NEXT SINGER COMING UP',
})

/**
 * Resolve the display status for a request.
 *
 * @param {{status?: string}} request
 * @param {number} [lineIndex] zero-based position among accepted (not yet
 *   called) requests; 0 means first in line, i.e. ON DECK.
 * @returns {{key: string, label: string, tone: string}}
 */
export function statusFor(request, lineIndex = -1) {
    switch (request?.status) {
        case 'pending':
            return STATUS.pending
        case 'up_next':
            return STATUS.onstage
        case 'completed':
            return STATUS.done
        case 'rejected':
            return STATUS.declined
        case 'cancelled':
            return STATUS.cancelled
        case 'archived':
            return STATUS.archived
        case 'accepted':
            return lineIndex === 0 ? STATUS.ondeck : STATUS.waiting
        default:
            return STATUS.waiting
    }
}

/**
 * Split an ordered public/host queue into the singer(s) on stage and the line.
 * Only `up_next` requests count as on stage; the first accepted request is
 * never promoted to "on stage" just because nobody has been called yet.
 */
export function splitStage(queue = []) {
    const onStage = []
    const line = []
    for (const item of queue) {
        if (item?.status === 'up_next') onStage.push(item)
        else if (item?.status === 'accepted' || item?.status === undefined) line.push(item)
    }
    return { onStage, line }
}

/** Human ordinal position label, e.g. 1 -> "#1". */
export function positionLabel(position) {
    return Number.isInteger(position) && position > 0 ? `#${position}` : ''
}
