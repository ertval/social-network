'use client';

import Link from 'next/link';
import { useEffect, useMemo, useState } from 'react';
import { ApiError, getCurrentUser, getUserProfile } from '@/lib/api';
import { formatRelativeDate } from '@/lib/helpers';
import { Post, Profile, User } from '@/lib/types';
import { useAuth } from '@/context/AuthContext';
import { feedPosts } from '@/mocks/posts';
import { mockProfiles } from '@/mocks/profiles';
import { searchResults, suggestedUsers } from '@/mocks/users';
import ProfileActions from './components/ProfileActions';
import ProfileActivityList from './components/ProfileActivityList';
import ProfileHeader from './components/ProfileHeader';
import ProfilePostList from './components/ProfilePostList';
import ProfilePrivateState from './components/ProfilePrivateState';
import ProfileUserInfo from './components/ProfileUserInfo';

interface ProfileContentProps {
    userId?: string;
}

const mockCurrentUserFallback: User = {
    id: '1',
    email: 'you@example.com',
    username: 'you',
    firstName: 'You',
    lastName: 'User',
    dateOfBirth: '1995-01-01',
    avatarUrl: '/images/user-avatar.png',
    nickname: 'you',
    aboutMe: 'Building cool things.',
    isPublic: true,
    createdAt: new Date(Date.now() - 1000 * 60 * 60 * 24 * 45).toISOString(),
    updatedAt: new Date().toISOString(),
};

const defaultProfileStats = {
    followersCount: 0,
    followingCount: 0,
    postsCount: 0,
};

function dedupeUsers(users: User[]): User[] {
    const byId = new Map<string, User>();
    users.forEach((u) => byId.set(u.id, u));
    return Array.from(byId.values());
}

export default function ProfileContent({ userId }: ProfileContentProps) {
    const { user: currentUser, setUser } = useAuth();

    const mockProfilesById = useMemo(
        () => new Map(mockProfiles.map((p) => [p.id, p])),
        []
    );

    const mockUsers = useMemo(
        () => dedupeUsers([...suggestedUsers, ...searchResults, ...feedPosts.map((p) => p.user)]),
        []
    );

    const mockUsersById = useMemo(
        () => new Map(mockUsers.map((u) => [u.id, u])),
        [mockUsers]
    );

    const isOwnProfile = useMemo(() => {
        if (!userId) return true;
        return currentUser?.id === userId;
    }, [currentUser, userId]);

    const [profile, setProfile] = useState<Profile | null>(null);
    const [loading, setLoading] = useState<boolean>(!isOwnProfile);
    const [error, setError] = useState<string>('');
    const [visibilityBusy, setVisibilityBusy] = useState<boolean>(false);

    useEffect(() => {
        const requestedUserId = userId ?? currentUser?.id;

        if (!requestedUserId && !isOwnProfile) {
            setError('User not found.');
            setProfile(null);
            setLoading(false);
            return;
        }

        let cancelled = false;

        async function loadProfile() {
            setLoading(true);
            setError('');

            try {
                if (isOwnProfile) {
                    const me = await getCurrentUser();
                    const merged = {
                        ...defaultProfileStats,
                        ...mockCurrentUserFallback,
                        ...(me.id ? mockProfilesById.get(me.id) : undefined),
                        ...me,
                    } as Profile;

                    if (!cancelled) {
                        setProfile(merged);
                        setUser(merged);
                    }
                    return;
                }

                const safeUserId = requestedUserId as string;
                try {
                    const remoteProfile = await getUserProfile(safeUserId);
                    if (!cancelled) setProfile(remoteProfile);
                } catch {
                    const profileFromProfiles = mockProfilesById.get(safeUserId);
                    const profileFromUsers = mockUsersById.get(safeUserId);

                    if (!profileFromProfiles && !profileFromUsers) {
                        throw new Error('Profile not found.');
                    }

                    const fallbackProfile = {
                        ...defaultProfileStats,
                        ...(profileFromUsers || {}),
                        ...(profileFromProfiles || {}),
                    } as Profile;

                    if (!cancelled) setProfile(fallbackProfile);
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
    }, [currentUser?.id, isOwnProfile, mockProfilesById, mockUsersById, setUser, userId]);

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

    const profilePosts = feedPosts.filter((post) => post.userId === profile.id);

    const relationCandidates = mockUsers.filter((u) => u.id !== profile.id);
    const profileSeed = profile.id.split('').reduce((acc, ch) => acc + ch.charCodeAt(0), 0);
    const rotation = relationCandidates.length > 0 ? profileSeed % relationCandidates.length : 0;
    const rotatedCandidates = [
        ...relationCandidates.slice(rotation),
        ...relationCandidates.slice(0, rotation),
    ];

    const midpoint = Math.ceil(rotatedCandidates.length / 2);
    const followingUsers = rotatedCandidates.slice(0, midpoint);
    const followerUsers = rotatedCandidates.slice(midpoint);
    const followerIds = followerUsers.map((u) => u.id);

    const viewerId = currentUser?.id;
    const viewerIsFollower = Boolean(viewerId && followerIds.includes(viewerId));
    const canViewPrivateData = profile.isPublic || isOwnProfile || viewerIsFollower;

    const activities = profilePosts
        .slice()
        .sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime())
        .slice(0, 8)
        .map((p) => ({
            id: `activity-${p.id}`,
            label: `Posted: ${p.content}`,
            when: formatRelativeDate(p.createdAt),
        }));

    async function handleToggleVisibility() {
        if (!isOwnProfile || visibilityBusy) return;
        if (!profile) return;

        setVisibilityBusy(true);
        const updatedProfile = {
            ...profile,
            isPublic: !profile.isPublic,
            updatedAt: new Date().toISOString(),
        } as Profile;

        setProfile(updatedProfile);
        setUser(updatedProfile);
        setVisibilityBusy(false);
    }

    return (
        <section className="profile-page">
            <div className="profile-card-main">
                <ProfileHeader profile={profile} followerUsers={followerUsers} followingUsers={followingUsers} />

                {canViewPrivateData ? (
                    <>
                        <ProfileUserInfo profile={profile} />
                        <ProfileActivityList activities={activities} />
                        <ProfilePostList profilePosts={profilePosts} />
                    </>
                ) : (
                    <ProfilePrivateState />
                )}

                <ProfileActions
                    isOwnProfile={isOwnProfile}
                    visibilityBusy={visibilityBusy}
                    isPublic={profile.isPublic !== false}
                    onToggleVisibility={handleToggleVisibility}
                />
            </div>
        </section>
    );
}