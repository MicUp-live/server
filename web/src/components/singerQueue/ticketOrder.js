/**
 * Order the singer's own tickets the way they will be called: on stage
 * first, then by queue position, then anything not yet in the public queue
 * (pending approval) in its original order.
 */
export function sortTicketsByPosition(requests, queue) {
    const rank = (req) => {
        if (req.status === 'up_next') return -1
        const i = queue.findIndex(q => q.id === req.id)
        return i < 0 ? Number.MAX_SAFE_INTEGER : i
    }
    return requests
        .map((req, order) => ({ req, order, r: rank(req) }))
        .sort((a, b) => (a.r - b.r) || (a.order - b.order))
        .map(x => x.req)
}
