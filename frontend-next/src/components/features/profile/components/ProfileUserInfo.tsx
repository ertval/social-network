import { Profile } from '@/lib/types';

interface ProfileUserInfoProps {
    profile: Profile;
}

function formatDateLong(value?: string) {
    if (!value) return 'N/A';
    const parsed = new Date(value);
    if (isNaN(parsed.getTime())) return value;
    return parsed.toLocaleDateString('en-GB', {
        day: '2-digit',
        month: 'short',
        year: 'numeric',
    });
}

export default function ProfileUserInfo({ profile }: ProfileUserInfoProps) {
    return (
        <>
            <div className="profile-info-section">
                <h2 className="profile-section-title">User Information</h2>
                <div className="profile-info-grid">
                    <div className="profile-info-item">
                        <span className="profile-info-label">First Name</span>
                        <span className="profile-info-value">{profile.firstName || 'N/A'}</span>
                    </div>
                    <div className="profile-info-item">
                        <span className="profile-info-label">Last Name</span>
                        <span className="profile-info-value">{profile.lastName || 'N/A'}</span>
                    </div>
                    <div className="profile-info-item">
                        <span className="profile-info-label">Username</span>
                        <span className="profile-info-value">@{profile.username}</span>
                    </div>
                    <div className="profile-info-item">
                        <span className="profile-info-label">Email</span>
                        <span className="profile-info-value">{profile.email || 'N/A'}</span>
                    </div>
                    <div className="profile-info-item">
                        <span className="profile-info-label">Nickname</span>
                        <span className="profile-info-value">{profile.nickname || 'N/A'}</span>
                    </div>
                    <div className="profile-info-item">
                        <span className="profile-info-label">Date of Birth</span>
                        <span className="profile-info-value">{formatDateLong(profile.dateOfBirth)}</span>
                    </div>
                    <div className="profile-info-item">
                        <span className="profile-info-label">Created</span>
                        <span className="profile-info-value">{formatDateLong(profile.createdAt)}</span>
                    </div>
                    <div className="profile-info-item">
                        <span className="profile-info-label">Last Updated</span>
                        <span className="profile-info-value">{formatDateLong(profile.updatedAt)}</span>
                    </div>
                </div>
            </div>

            <div className="profile-about-section">
                <h2 className="profile-section-title">About</h2>
                <p className="profile-about-text">{profile.aboutMe || 'No bio has been added yet.'}</p>
            </div>
        </>
    );
}
