import { http, HttpResponse } from 'msw';
import type { Comment } from '@/lib/types';
import { mockComments, defaultComments } from '../comments';
import { mockCurrentUser } from '../users';
import { getMockUser } from './auth';

let commentsState: Record<string, Comment[]> = { ...mockComments };

export const resetMockComments = (): void => {
  commentsState = { ...mockComments };
};

export const commentHandlers = [
  http.get('/api/v1/comments/topic/votes', ({ request }) => {
    const url = new URL(request.url);
    const topicId = url.searchParams.get('topicId') || '1';
    const comments = commentsState[topicId] || defaultComments;
    return HttpResponse.json({ data: comments });
  }),

  http.get('/api/v1/comments/get', ({ request }) => {
    const url = new URL(request.url);
    const id = url.searchParams.get('id');

    let foundComment: Comment | undefined;
    for (const list of Object.values(commentsState)) {
      foundComment = list.find((c) => c.id === id || c.id === `c${id}`);
      if (foundComment) break;
    }

    const comment = foundComment || defaultComments[0];
    return HttpResponse.json({ data: comment });
  }),

  http.post('/api/v1/comments/create', async ({ request }) => {
    let topicId = '1';
    let content = 'New mock comment';

    const contentType = request.headers.get('content-type') || '';
    if (contentType.includes('multipart/form-data')) {
      const formData = await request.formData();
      topicId = (formData.get('topicId') as string) || topicId;
      content = (formData.get('content') as string) || content;
    } else {
      const body = (await request.json().catch(() => ({}))) as Record<
        string,
        string | undefined
      >;
      topicId = body.topicId || topicId;
      content = body.content || content;
    }

    const author = getMockUser() || mockCurrentUser;
    const newComment: Comment = {
      id: `c-${Date.now()}`,
      postId: topicId,
      userId: author.id,
      user: author,
      content,
      createdAt: new Date().toISOString(),
    };

    if (!commentsState[topicId]) {
      commentsState[topicId] = [];
    }
    commentsState[topicId].push(newComment);

    return HttpResponse.json({ data: newComment }, { status: 201 });
  }),

  http.post('/api/v1/comments/vote', () => {
    return HttpResponse.json({ data: null });
  }),

  http.delete('/api/v1/comments/delete', () => {
    return HttpResponse.json({ data: null });
  }),

  http.get('/api/v1/groups/posts/:postId/comments', ({ params }) => {
    const postId = params.postId as string;
    const comments = commentsState[postId] || defaultComments;
    return HttpResponse.json({
      data: {
        data: comments,
        page: 1,
        pageSize: 10,
        totalCount: comments.length,
        totalPages: 1,
      },
    });
  }),

  http.post('/api/v1/groups/posts/:postId/comments', async ({ params, request }) => {
    const postId = params.postId as string;
    let content = 'New group post comment';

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
    const newComment: Comment = {
      id: `c-${Date.now()}`,
      postId,
      userId: author.id,
      user: author,
      content,
      createdAt: new Date().toISOString(),
    };

    if (!commentsState[postId]) {
      commentsState[postId] = [];
    }
    commentsState[postId].push(newComment);

    return HttpResponse.json({ data: newComment }, { status: 201 });
  }),
];
