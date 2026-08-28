import { http, HttpResponse } from 'msw';
import type { User, Profile } from '@/lib/types';
import { allMockUsers, mockCurrentUser } from '../users';
import { getMockUser, setMockUser } from './auth';

export const userHandlers = [
  http.get('/api/v1/user/profile', ({ request }) => {
    const url = new URL(request.url);
    const userId = url.searchParams.get('user_id') || url.searchParams.get('userId');
    const user = allMockUsers.find((u) => u.id === userId) || {
      ...mockCurrentUser,
      id: userId || '1',
    };

    const profile: Profile = {
      ...user,
      followersCount: 12,
      followingCount: 8,
      postsCount: 5,
      isFollowing: false,
      isPending: false,
    };

    return HttpResponse.json({ data: profile });
  }),

  http.put('/api/v1/user/update', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<User>;
    const current = getMockUser() || mockCurrentUser;
    const updated: User = {
      ...current,
      ...body,
      updatedAt: new Date().toISOString(),
    };
    setMockUser(updated);
    return HttpResponse.json({ data: updated });
  }),

  http.post('/api/v1/user/privacy', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as {
      isPrivate?: boolean;
    };
    const current = getMockUser();
    if (current && typeof body.isPrivate === 'boolean') {
      setMockUser({
        ...current,
        isPublic: !body.isPrivate,
      });
    }
    return HttpResponse.json({ data: null });
  }),

  http.get('/api/v1/users', ({ request }) => {
    const url = new URL(request.url);
    const query = url.searchParams.get('query')?.toLowerCase();
    const excludeFollowedOf = url.searchParams.get('excludeFollowedOf');
    const page = parseInt(url.searchParams.get('page') || '1', 10);
    const pageSize = parseInt(url.searchParams.get('pageSize') || '10', 10);

    let users = [...allMockUsers];

    if (query) {
      users = users.filter(
        (u) =>
          u.username.toLowerCase().includes(query) ||
          u.firstName.toLowerCase().includes(query) ||
          u.lastName.toLowerCase().includes(query) ||
          u.email.toLowerCase().includes(query)
      );
    }

    if (excludeFollowedOf) {
      users = users.filter((u) => u.id !== excludeFollowedOf);
    }

    const start = (page - 1) * pageSize;
    const paginated = users.slice(start, start + pageSize);

    return HttpResponse.json({
      data: {
        data: paginated,
        page,
        pageSize,
        totalCount: users.length,
        totalPages: Math.ceil(users.length / pageSize) || 1,
      },
    });
  }),
];
