import { http, HttpResponse } from 'msw';
import type { FollowRequest } from '@/lib/types';
import { suggestedUsers, allMockUsers, mockCurrentUser } from '../users';

export const followHandlers = [
  http.post('/api/v1/follow', () => {
    return HttpResponse.json({ data: { status: 'following' } });
  }),

  http.post('/api/v1/follow/accept', () => {
    return HttpResponse.json({ data: null });
  }),

  http.post('/api/v1/follow/decline', () => {
    return HttpResponse.json({ data: null });
  }),

  http.post('/api/v1/follow/unfollow', () => {
    return HttpResponse.json({ data: null });
  }),

  http.get('/api/v1/follow/followers', () => {
    return HttpResponse.json({ data: suggestedUsers.slice(0, 3) });
  }),

  http.get('/api/v1/follow/following', () => {
    return HttpResponse.json({ data: suggestedUsers.slice(2, 5) });
  }),

  http.get('/api/v1/follow/requests', () => {
    const requests: FollowRequest[] = [
      {
        id: 'freq-1',
        requesterId: '7',
        requester: allMockUsers[6],
        targetId: mockCurrentUser.id,
        target: mockCurrentUser,
        status: 'pending',
        createdAt: new Date().toISOString(),
      },
    ];
    return HttpResponse.json({ data: requests });
  }),
];
