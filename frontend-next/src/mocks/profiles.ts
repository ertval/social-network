import type { Profile } from '../lib/types';
import { suggestedUsers } from './users';

export const mockProfiles: Profile[] = suggestedUsers.map((user, index) => ({
    ...user,
    followersCount: 100 + index * 7,
    followingCount: 50 + index * 5,
    postsCount: 12 + index * 3,
    isFollowing: index % 2 === 0,
    isPending: false,
}));