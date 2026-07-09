interface ProfileActionsProps {
    isOwnProfile: boolean;
    visibilityBusy: boolean;
    isPublic: boolean;
    onToggleVisibility: () => void;
}

export default function ProfileActions({
    isOwnProfile,
    visibilityBusy,
    isPublic,
    onToggleVisibility,
}: ProfileActionsProps) {
    return (
        <div className="profile-actions">
            {isOwnProfile ? (
                <button
                    type="button"
                    className="profile-action-btn"
                    onClick={onToggleVisibility}
                    disabled={visibilityBusy}
                >
                    {visibilityBusy ? 'Updating...' : isPublic ? 'Set Profile Private' : 'Set Profile Public'}
                </button>
            ) : (
                <button type="button" className="profile-action-btn" disabled>
                    Follow (mock)
                </button>
            )}
        </div>
    );
}
