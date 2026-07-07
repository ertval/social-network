'use client';

import Image from 'next/image';
import Link from 'next/link';
import { useEffect, useMemo, useState } from 'react';
import { ApiError, getCurrentUser, getUserProfile, toggleProfilePrivacy } from '@/lib/api';
import { formatRelativeDate, getDisplayName, getFileUrl } from '@/lib/helpers';
import { User } from '@/lib/types';
import { useAuth } from '@/context/AuthContext';

interface ProfileContentProps {
    userId?: string;
}

export default function ProfileContent({ userId }: ProfileContentProps) {
    const { user: currentUser, setUser } = useAuth();

    const isOwnProfile = useMemo(() => {
        if (!userId) return true;
        return currentUser?.id === userId;
    }, [currentUser, userId]);

    const [profile, setProfile] = useState<User | null>(null);
    const [loading, setLoading] = useState<boolean>(!isOwnProfile);
    const [error, setError] = useState<string>('');
    const [visibilityBusy, setVisibilityBusy] = useState<boolean>(false);
    const [visibilityError, setVisibilityError] = useState<string>('');

    useEffect(() => {
        const requestedUserId = userId ?? currentUser?.id;

        if (!requestedUserId) {
            setError('User not found.');
            setProfile(null);
            setLoading(false);
            return;
        }
        const safeUserId: string = requestedUserId;

        let cancelled = false;

        async function loadProfile() {
            setLoading(true);
            setError('');

            try {
                const data = isOwnProfile ? await getCurrentUser() : await getUserProfile(safeUserId);
                if (!cancelled) {
                    setProfile(data);
                    if (isOwnProfile) setUser(data);
                }
            } catch (err) {
                if (cancelled) return;
                const msg = err instanceof ApiError ? err.message : 'Failed to load profile.';
                setError(msg);
                setProfile(null);
            } finally {
                if (!cancelled) setLoading(false);
            }
        }

        loadProfile();

        return () => {
            cancelled = true;
        };
    }, [currentUser?.id, isOwnProfile, setUser, userId]);

    if (loading) {
        return (
            <div className="page-loading">
                <div className="page-loading-spinner" />
            </div>
        );
    }

    if (error || !profile) {
        return (
            <section className="profile-page">
                <div className="profile-empty-state">
                    <h1 className="profile-page-title">Profile</h1>
                    <p className="profile-empty-text">{error || 'Profile not found.'}</p>
                    <Link href="/" className="profile-back-link">
                        Go back home
                    </Link>
                </div>
            </section>
        );
    }

    const displayName = getDisplayName(profile);
    const joinedAt = formatRelativeDate(profile.createdAt);
    const visibilityLabel = profile.isPublic !== false ? 'Public' : 'Private';

    async function handleToggleVisibility() {
        if (!isOwnProfile || visibilityBusy) return;
        if (!profile) return;

        const previousProfile = profile;
        const optimisticNextVisibility = !(previousProfile.isPublic !== false);

        setVisibilityBusy(true);
        setVisibilityError('');
        setError('');
        setProfile({ ...previousProfile, isPublic: optimisticNextVisibility });

        try {
            const updated = await toggleProfilePrivacy();
            setProfile(updated);
            setUser(updated);
        } catch (err) {
            const msg = err instanceof ApiError ? err.message : 'Failed to update profile visibility.';
            if (err instanceof ApiError && err.isNotFound) {
                setVisibilityError('Visibility toggle endpoint is not available on the backend yet.');
            } else {
                setVisibilityError(msg);
            }
            setProfile(previousProfile);
        } finally {
            setVisibilityBusy(false);
        }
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

    return (
        <section className="profile-page">
            <div className="profile-card-main">
                <div className="profile-hero">
                    <div className="profile-avatar-wrap">
                        <Image
                            src={getFileUrl(profile.avatarUrl)}
                            alt={displayName}
                            width={120}
                            height={120}
                            className="profile-avatar-image"
                        />
                    </div>

                    <div className="profile-hero-details">
                        <h1 className="profile-page-title">{displayName}</h1>
                        <p className="profile-handle">@{profile.username}</p>

                        <div className="profile-meta-list">
                            {profile.nickname && (
                                <span className="profile-meta-pill">Nickname: {profile.nickname}</span>
                            )}
                            <span className="profile-meta-pill">Visibility: {visibilityLabel}</span>
                            <span className="profile-meta-pill">Joined: {joinedAt || 'N/A'}</span>
                        </div>
                    </div>
                </div>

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
                    <p className="profile-about-text">
                        {profile.aboutMe || 'No bio has been added yet.'}
                    </p>
                </div>

                <div className="profile-actions">
                    {isOwnProfile ? (
                        <>
                            <button
                                type="button"
                                className="profile-action-btn"
                                onClick={handleToggleVisibility}
                                disabled={visibilityBusy}
                            >
                                {visibilityBusy
                                    ? 'Updating...'
                                    : profile.isPublic !== false
                                        ? 'Set Profile Private'
                                        : 'Set Profile Public'}
                            </button>
                            {visibilityError && (
                                <p className="profile-visibility-error">{visibilityError}</p>
                            )}
                        </>
                    ) : (
                        <button type="button" className="profile-action-btn" disabled>
                            Follow (coming soon)
                        </button>
                    )}
                </div>
            </div>
        </section>
    );
}