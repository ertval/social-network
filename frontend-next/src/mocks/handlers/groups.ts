import { http, HttpResponse } from 'msw';
import type {
  Group,
  GroupMember,
  GroupJoinRequest,
  GroupInvitation,
  Post,
  GroupPresence,
} from '@/lib/types';
import { mockGroups } from '../groups';
import { mockGroupPosts, defaultGroupPosts } from '../group-posts';
import { mockGroupInvitations } from '../group-invitations';
import { mockCurrentUser, allMockUsers } from '../users';
import { getMockUser } from './auth';

let groupsState: Group[] = [...mockGroups];

export const resetMockGroups = (): void => {
  groupsState = [...mockGroups];
};

export const groupHandlers = [
  http.get('/api/v1/groups/mine', ({ request }) => {
    const url = new URL(request.url);
    const page = parseInt(url.searchParams.get('page') || '1', 10);
    const limit = parseInt(url.searchParams.get('limit') || '20', 10);

    const joined = groupsState.filter((g) => g.membershipStatus === 'member');
    const start = (page - 1) * limit;
    const paginated = joined.slice(start, start + limit);

    return HttpResponse.json({
      data: {
        data: paginated,
        page,
        pageSize: limit,
        totalCount: joined.length,
        totalPages: Math.ceil(joined.length / limit) || 1,
      },
    });
  }),

  http.get('/api/v1/groups/invitations/pending', () => {
    const allInvitations: GroupInvitation[] = [];
    Object.values(mockGroupInvitations).forEach((invs) => {
      allInvitations.push(...invs);
    });
    return HttpResponse.json({ data: allInvitations });
  }),

  http.get('/api/v1/groups', ({ request }) => {
    const url = new URL(request.url);
    const query = url.searchParams.get('query')?.toLowerCase();
    const page = parseInt(url.searchParams.get('page') || '1', 10);
    const limit = parseInt(url.searchParams.get('limit') || '20', 10);

    let filtered = [...groupsState];
    if (query) {
      filtered = filtered.filter(
        (g) =>
          g.title.toLowerCase().includes(query) ||
          g.description.toLowerCase().includes(query)
      );
    }

    const start = (page - 1) * limit;
    const paginated = filtered.slice(start, start + limit);

    return HttpResponse.json({
      data: {
        data: paginated,
        page,
        pageSize: limit,
        totalCount: filtered.length,
        totalPages: Math.ceil(filtered.length / limit) || 1,
      },
    });
  }),

  http.post('/api/v1/groups', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as {
      title?: string;
      description?: string;
    };
    const creator = getMockUser() || mockCurrentUser;

    const newGroup: Group = {
      id: String(Date.now()),
      title: body.title || 'New Group',
      description: body.description || 'Group description',
      creatorId: creator.id,
      creator,
      membersCount: 1,
      membershipStatus: 'member',
      createdAt: new Date().toISOString(),
    };

    groupsState = [newGroup, ...groupsState];
    return HttpResponse.json({ data: newGroup }, { status: 201 });
  }),

  http.get('/api/v1/groups/:id/posts', ({ params, request }) => {
    const id = params.id as string;
    const url = new URL(request.url);
    const page = parseInt(url.searchParams.get('page') || '1', 10);
    const limit = parseInt(url.searchParams.get('limit') || '10', 10);

    const posts = mockGroupPosts[id] || defaultGroupPosts;
    const start = (page - 1) * limit;
    const paginated = posts.slice(start, start + limit);

    return HttpResponse.json({
      data: {
        data: paginated,
        page,
        pageSize: limit,
        totalCount: posts.length,
        totalPages: Math.ceil(posts.length / limit) || 1,
      },
    });
  }),

  http.post('/api/v1/groups/:id/posts', async ({ params, request }) => {
    const groupId = params.id as string;
    let content = 'New mock group post';

    const contentType = request.headers.get('content-type') || '';
    if (contentType.includes('multipart/form-data')) {
      const formData = await request.formData();
      content = (formData.get('content') as string) || content;
    } else {
      const body = (await request.json().catch(() => ({}))) as Record<
        string,
        string | undefined
      >;
      content = body.content || content;
    }

    const author = getMockUser() || mockCurrentUser;
    const newPost: Post = {
      id: `gp-${Date.now()}`,
      userId: author.id,
      user: author,
      content,
      groupId,
      privacy: 'public',
      commentsCount: 0,
      likesCount: 0,
      isLiked: false,
      createdAt: new Date().toISOString(),
    };

    return HttpResponse.json({ data: newPost }, { status: 201 });
  }),

  http.post('/api/v1/groups/posts/:postId/vote', () => {
    return HttpResponse.json({ data: null });
  }),

  http.get('/api/v1/groups/:id/members', ({ params, request }) => {
    const groupId = params.id as string;
    const url = new URL(request.url);
    const page = parseInt(url.searchParams.get('page') || '1', 10);
    const limit = parseInt(url.searchParams.get('limit') || '20', 10);

    const members: GroupMember[] = allMockUsers.map((u, idx) => ({
      groupId,
      userId: u.id,
      user: u,
      role: idx === 0 ? 'creator' : 'member',
      joinedAt: new Date().toISOString(),
    }));

    const start = (page - 1) * limit;
    const paginated = members.slice(start, start + limit);

    return HttpResponse.json({
      data: {
        data: paginated,
        page,
        pageSize: limit,
        totalCount: members.length,
        totalPages: Math.ceil(members.length / limit) || 1,
      },
    });
  }),

  http.post('/api/v1/groups/:id/invite', () => {
    return HttpResponse.json({ data: null });
  }),

  http.get('/api/v1/groups/:id/invitations/sent', () => {
    return HttpResponse.json({ data: ['7', '8'] });
  }),

  http.post('/api/v1/groups/:id/invite/respond', () => {
    return HttpResponse.json({ data: { status: 'member' } });
  }),

  http.post('/api/v1/groups/:id/request', () => {
    return HttpResponse.json({ data: null });
  }),

  http.get('/api/v1/groups/:id/requests/pending', ({ params }) => {
    const groupId = params.id as string;
    const group = groupsState.find((g) => g.id === groupId) || groupsState[0];
    const pending: GroupJoinRequest[] = [
      {
        id: 'req-1',
        groupId,
        group,
        requesterId: '7',
        requester: allMockUsers[6],
        createdAt: new Date().toISOString(),
      },
    ];
    return HttpResponse.json({ data: pending });
  }),

  http.put('/api/v1/groups/requests/:requestId', () => {
    return HttpResponse.json({ data: null });
  }),

  http.delete('/api/v1/groups/:id/leave', () => {
    return HttpResponse.json({ data: null });
  }),

  http.get('/api/v1/groups/:id/presence', ({ params }) => {
    const groupId = params.id as string;
    const presence: GroupPresence = {
      groupId,
      total: 5,
      online: 3,
      members: [
        { id: '1', isOnline: true },
        { id: '2', isOnline: true },
        { id: '3', isOnline: false },
        { id: '4', isOnline: true },
        { id: '5', isOnline: false },
      ],
    };
    return HttpResponse.json({ data: presence });
  }),

  http.get('/api/v1/groups/:id', ({ params }) => {
    const id = params.id as string;
    const group = groupsState.find((g) => g.id === id) || groupsState[0];
    return HttpResponse.json({ data: group });
  }),

  http.put('/api/v1/groups/:id', async ({ params, request }) => {
    const id = params.id as string;
    const body = (await request.json().catch(() => ({}))) as Partial<Group>;
    const index = groupsState.findIndex((g) => g.id === id);
    if (index !== -1) {
      groupsState[index] = { ...groupsState[index], ...body };
      return HttpResponse.json({ data: groupsState[index] });
    }
    const updated = { ...groupsState[0], id, ...body };
    return HttpResponse.json({ data: updated });
  }),

  http.delete('/api/v1/groups/:id', ({ params }) => {
    const id = params.id as string;
    groupsState = groupsState.filter((g) => g.id !== id);
    return HttpResponse.json({ data: null });
  }),
];
