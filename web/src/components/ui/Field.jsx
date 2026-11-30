let fieldSeq = 0

/**
 * Label + control + hint/error. Pass `multiline` for a textarea, or
 * `children` to wrap a custom control.
 */
export function Field({ label, hint, error, id, multiline = false, children, class: className = '', ...inputProps }) {
    const fieldId = id || `ui-field-${++fieldSeq}`
    const describedBy = error ? `${fieldId}-error` : hint ? `${fieldId}-hint` : undefined
    const Control = multiline ? 'textarea' : 'input'
    return (
        <div class={`ui-field ${error ? 'has-error' : ''} ${className}`.trim()}>
            {label && <label class="ui-field__label" for={fieldId}>{label}</label>}
            {children || (
                <Control
                    id={fieldId}
                    class="ui-field__control"
                    aria-invalid={error ? 'true' : undefined}
                    aria-describedby={describedBy}
                    {...inputProps}
                />
            )}
            {error ? (
                <p id={`${fieldId}-error`} class="ui-field__error">{error}</p>
            ) : hint ? (
                <p id={`${fieldId}-hint`} class="ui-field__hint">{hint}</p>
            ) : null}
        </div>
    )
}
