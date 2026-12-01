import { useState, useEffect } from 'preact/hooks'
import { Button, Field, Sheet } from '../../../components/ui/index.js'
import './QueueDialogs.css'

export function AnnouncementModal({
    isOpen,
    onClose,
    currentEvent,
    onSaveAnnouncement,
    updatingFeatures = false,
}) {
    const [announcementText, setAnnouncementText] = useState('')

    useEffect(() => {
        if (isOpen) {
            setAnnouncementText(currentEvent?.announcement || '')
        }
    }, [isOpen, currentEvent?.announcement])

    const close = () => {
        if (!updatingFeatures) onClose()
    }

    const handleSubmit = async (e) => {
        e.preventDefault()
        if (await onSaveAnnouncement(announcementText)) onClose()
    }

    const handleClear = async () => {
        setAnnouncementText('')
        if (await onSaveAnnouncement('')) onClose()
    }

    return (
        <Sheet
            open={isOpen}
            title="Broadcast Shout-Out"
            subtitle="The announcement appears on the stage display and singer phones."
            labelledBy="announcement-title"
            onClose={close}
            footer={(
                <>
                    <Button onClick={close} disabled={updatingFeatures}>Cancel</Button>
                    <Button type="submit" variant="main" form="announcement-form" disabled={updatingFeatures}>
                        {updatingFeatures ? 'Saving...' : 'Broadcast'}
                    </Button>
                </>
            )}
        >
            <form id="announcement-form" onSubmit={handleSubmit}>
                <Field
                    multiline
                    id="announcement-text"
                    label="Announcement"
                    placeholder="e.g. Last call for singer signups!"
                    hint={`${announcementText.length}/140 characters`}
                    value={announcementText}
                    onInput={e => setAnnouncementText(e.currentTarget.value)}
                    rows={3}
                    maxLength={140}
                />
            </form>
            {currentEvent?.announcement && (
                <Button size="sm" variant="danger" class="announcement-clear" onClick={handleClear} disabled={updatingFeatures}>
                    Clear Announcement
                </Button>
            )}
        </Sheet>
    )
}
