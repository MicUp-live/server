export function SingerScreenNameBanner({ screenName, onOpenEdit }) {
    return (
        <div class="singer-name-row">
            <span class="singer-name-row__text">
                Singing as <strong>{screenName || 'Singer'}</strong>
            </span>
            <button
                type="button"
                onClick={onOpenEdit}
                class="singer-link-btn"
                id="btn-change-screen-name-queue"
            >
                Change name
            </button>
        </div>
    )
}
