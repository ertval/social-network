import { http, HttpResponse } from 'msw';
import type { Post } from '@/lib/types';
import { feedPosts } from '../posts';
import { mockCurrentUser } from '../users';
import { getMockUser } from './auth';

let mockPostsState: Post[] = [...feedPosts];

export const resetMockPosts = (): void => {
  mockPostsState = [...feedPosts];
};

export const postHandlers = [
  http.get('/api/v1/topics/feed', ({ request }) => {
    const url = new URL(request.url);
    const page = parseInt(url.searchParams.get('page') || '1', 10);
    const limit = parseInt(
      url.searchParams.get('limit') || url.searchParams.get('pageSize') || '10',
      10
    );

    const start = (page - 1) * limit;
    const paginated = mockPostsState.slice(start, start + limit);

    return HttpResponse.json({
      data: {
        data: paginated,
        page,
        pageSize: limit,
        totalCount: mockPostsState.length,
        totalPages: Math.ceil(mockPostsState.length / limit) || 1,
      },
    });
  }),

  http.get('/api/v1/topics/user', ({ request }) => {
    const url = new URL(request.url);
    const userId = url.searchParams.get('userId');
    const page = parseInt(url.searchParams.get('page') || '1', 10);
    const limit = parseInt(
      url.searchParams.get('limit') || url.searchParams.get('pageSize') || '10',
      10
    );

    const filtered = userId
      ? mockPostsState.filter((p) => p.userId === userId)
      : mockPostsState;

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

  http.get('/api/v1/topics/get', ({ request }) => {
    const url = new URL(request.url);
    const id = url.searchParams.get('id');
    const post = mockPostsState.find((p) => p.id === id) || mockPostsState[0];
    return HttpResponse.json({ data: post });
  }),

  http.post('/api/v1/topics/create', async ({ request }) => {
    let content = 'New mock post';
    let privacy: 'public' | 'followers' | 'private' = 'public';

    const contentType = request.headers.get('content-type') || '';
    if (contentType.includes('multipart/form-data')) {
      const formData = await request.formData();
      content = (formData.get('content') as string) || content;
      privacy = ((formData.get('privacy') as string) ||
        privacy) as typeof privacy;
    } else {
      const body = (await request.json().catch(() => ({}))) as Record<
        string,
        string | undefined
      >;
      content = body.content || content;
      privacy = (body.privacy as typeof privacy) || privacy;
    }

    const author = getMockUser() || mockCurrentUser;
    const newPost: Post = {
      id: String(Date.now()),
      userId: author.id,
      user: author,
      content,
      privacy,
      commentsCount: 0,
      likesCount: 0,
      isLiked: false,
      createdAt: new Date().toISOString(),
    };

    mockPostsState = [newPost, ...mockPostsState];
    return HttpResponse.json({ data: newPost }, { status: 201 });
  }),

  http.delete('/api/v1/topics/delete', ({ request }) => {
    const url = new URL(request.url);
    const id = url.searchParams.get('id');
    if (id) {
      mockPostsState = mockPostsState.filter((p) => p.id !== id);
    }
    return HttpResponse.json({ data: null });
  }),

  http.post('/api/v1/topics/vote', () => {
    return HttpResponse.json({ data: null });
  }),
];
