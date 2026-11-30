/**
 * Segmented tabs. `items` = [{ id, label, count? }].
 */
export function Tabs({ items = [], value, onChange, label = 'Sections', class: className = '', ...rest }) {
    return (
        <div class={`ui-tabs ${className}`.trim()} role="tablist" aria-label={label} {...rest}>
            {items.map(item => {
                const active = item.id === value
                return (
                    <button
                        key={item.id}
                        type="button"
                        role="tab"
                        aria-selected={active ? 'true' : 'false'}
                        class={`ui-tab ${active ? 'is-active' : ''}`}
                        onClick={() => onChange?.(item.id)}
                        data-testid={item.testId}
                    >
                        <span>{item.label}</span>
                        {Number.isInteger(item.count) && <span class="ui-tab__count">{item.count}</span>}
                    </button>
                )
            })}
        </div>
    )
}
