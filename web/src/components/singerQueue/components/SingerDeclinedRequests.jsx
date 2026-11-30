import { Icon } from '../../ui/Icon.jsx'

export function SingerDeclinedRequests({ declinedRequests, onDismiss }) {
    if (!declinedRequests || declinedRequests.length === 0) return null

    return (
        <section class="singer-section">
            <h4 class="singer-section__label singer-section__label--error">
                Declined ({declinedRequests.length})
            </h4>
            <div class="singer-tickets">
                {declinedRequests.map((req) => (
                    <article key={req.id} class="singer-declined" data-testid="singer-declined">
                        <div class="singer-declined__body">
                            <div class="singer-ticket__title">{req.song_title}</div>
                            {req.song_artist && <div class="singer-ticket__meta">{req.song_artist}</div>}
                            <p class="singer-declined__reason">
                                <span class="ui-micro">Host note</span>{' '}
                                {req.decline_reason || 'Host was unable to accept this song request.'}
                            </p>
                        </div>
                        <button
                            type="button"
                            onClick={() => onDismiss(req.id)}
                            title="Dismiss notice"
                            aria-label="Dismiss notice"
                            class="ui-btn ui-btn--ghost ui-btn--sm ui-btn--icon-only"
                        >
                            <Icon name="x" size={16} />
                        </button>
                    </article>
                ))}
            </div>
        </section>
    )
}
