'use client';

import { useState } from 'react';
import Link from 'next/link';
import Image from 'next/image';
import { formatRelativeDate, getDisplayName, getFileUrl } from '@/lib/helpers';
import { Profile, User } from '@/lib/types';

interface ProfileHeaderProps {
    profile: Profile;
    followerUsers: User[];
    followingUsers: User[];
}

export default function ProfileHeader({ profile, followerUsers, followingUsers }: ProfileHeaderProps) {
    const [openDropdown, setOpenDropdown] = useState<'followers' | 'following' | null>(null);
    const displayName = getDisplayName(profile);
    const joinedAt = formatRelativeDate(profile.createdAt);
    const visibilityLabel = profile.isPublic !== false ? 'Public' : 'Private';

    return (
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
                <div className="profile-hero-top">
                    <h1 className="profile-page-title">{displayName}</h1>
                    <div className="profile-stats">
                        <div className="profile-stat">
                            <span className="profile-stat-value">{profile.postsCount}</span>
                            <span className="profile-stat-label">posts</span>
                        </div>
                        <button
                            className="profile-stat profile-stat-button"
                            onClick={() => setOpenDropdown(openDropdown === 'followers' ? null : 'followers')}
                        >
                            <span className="profile-stat-value">{followerUsers.length}</span>
                            <span className="profile-stat-label">followers</span>
                        </button>
                        <button
                            className="profile-stat profile-stat-button"
                            onClick={() => setOpenDropdown(openDropdown === 'following' ? null : 'following')}
                        >
                            <span className="profile-stat-value">{followingUsers.length}</span>
                            <span className="profile-stat-label">following</span>
                        </button>
                    </div>
                </div>

                {openDropdown && (
                    <div className="profile-dropdown">
                        {openDropdown === 'followers' && (
                            <div className="profile-dropdown-content">
                                <h4>Followers</h4>
                                <ul className="profile-dropdown-list">
                                    {followerUsers.length > 0 ? (
                                        followerUsers.map((u) => (
                                            <li key={`follower-${u.id}`}>
                                                <Link href={`/profile/${u.id}`} className="profile-dropdown-link">
                                                    @{u.username}
                                                </Link>
                                            </li>
                                        ))
                                    ) : (
                                        <li className="profile-dropdown-empty">No followers yet.</li>
                                    )}
                                </ul>
                            </div>
                        )}
                        {openDropdown === 'following' && (
                            <div className="profile-dropdown-content">
                                <h4>Following</h4>
                                <ul className="profile-dropdown-list">
                                    {followingUsers.length > 0 ? (
                                        followingUsers.map((u) => (
                                            <li key={`following-${u.id}`}>
                                                <Link href={`/profile/${u.id}`} className="profile-dropdown-link">
                                                    @{u.username}
                                                </Link>
                                            </li>
                                        ))
                                    ) : (
                                        <li className="profile-dropdown-empty">Not following anyone yet.</li>
                                    )}
                                </ul>
                            </div>
                        )}
                    </div>
                )}

                <p className="profile-handle">@{profile.username}</p>

                <div className="profile-meta-list">
                    {profile.nickname && <span className="profile-meta-pill">Nickname: {profile.nickname}</span>}
                    <span className="profile-meta-pill">Visibility: {visibilityLabel}</span>
                    <span className="profile-meta-pill">Joined: {joinedAt || 'N/A'}</span>
                </div>
            </div>
        </div>
    );
}
