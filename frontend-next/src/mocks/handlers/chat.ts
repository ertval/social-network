import { http, HttpResponse } from 'msw';
import type { Chat, ChatMessage, GroupChatMessageWire } from '@/lib/types';
import { suggestedUsers, mockCurrentUser } from '../users';

const mockChats: Chat[] = [
  {
    id: 'chat-1',
    participants: [
      {
        id: suggestedUsers[0].id,
        username: suggestedUsers[0].username,
        avatarUrl: suggestedUsers[0].avatarUrl,
        isOnline: true,
        lastMessageAt: new Date(Date.now() - 300000).toISOString(),
      },
    ],
    unreadCount: 1,
    createdAt: new Date(Date.now() - 86400000 * 2).toISOString(),
    lastMessage: {
      id: 'msg-1',
      senderId: suggestedUsers[0].id,
      sender: suggestedUsers[0],
      receiverId: mockCurrentUser.id,
      content: 'Hey John, did you check the new update?',
      type: 'private',
      createdAt: new Date(Date.now() - 300000).toISOString(),
    },
  },
  {
    id: 'chat-2',
    participants: [
      {
        id: suggestedUsers[1].id,
        username: suggestedUsers[1].username,
        avatarUrl: suggestedUsers[1].avatarUrl,
        isOnline: false,
        lastMessageAt: new Date(Date.now() - 3600000).toISOString(),
      },
    ],
    unreadCount: 0,
    createdAt: new Date(Date.now() - 86400000 * 5).toISOString(),
  },
];

const mockChatMessages: Record<string, ChatMessage[]> = {
  'chat-1': [
    {
      id: 'msg-0',
      senderId: mockCurrentUser.id,
      sender: mockCurrentUser,
      receiverId: suggestedUsers[0].id,
      content: 'Hey Jane!',
      type: 'private',
      createdAt: new Date(Date.now() - 600000).toISOString(),
    },
    {
      id: 'msg-1',
      senderId: suggestedUsers[0].id,
      sender: suggestedUsers[0],
      receiverId: mockCurrentUser.id,
      content: 'Hey John, did you check the new update?',
      type: 'private',
      createdAt: new Date(Date.now() - 300000).toISOString(),
    },
  ],
};

export const chatHandlers = [
  http.get('/api/v1/chat/users', () => {
    return HttpResponse.json({ data: mockChats });
  }),

  http.post('/api/v1/chat/start', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as {
      userId?: string;
    };
    const chatId = `chat-${body.userId || Date.now()}`;
    return HttpResponse.json({ data: { id: chatId } });
  }),

  http.get('/api/v1/chat/history', ({ request }) => {
    const url = new URL(request.url);
    const chatId = url.searchParams.get('chatId') || 'chat-1';
    const messages = mockChatMessages[chatId] || [
      {
        id: 'msg-default',
        senderId: suggestedUsers[0].id,
        sender: suggestedUsers[0],
        content: 'Hello there!',
        type: 'private',
        createdAt: new Date().toISOString(),
      },
    ];
    return HttpResponse.json({ data: messages });
  }),

  http.get('/api/v1/groups/:groupId/chat/messages', ({ params }) => {
    const groupId = params.groupId as string;
    const messages: GroupChatMessageWire[] = [
      {
        id: 'gmsg-1',
        group_id: groupId,
        sender_id: '1',
        content: 'Hello group members!',
        created_at: new Date(Date.now() - 3600000).toISOString(),
      },
      {
        id: 'gmsg-2',
        group_id: groupId,
        sender_id: '2',
        content: 'Welcome everyone!',
        created_at: new Date(Date.now() - 1800000).toISOString(),
      },
    ];
    return HttpResponse.json({ data: messages });
  }),
];
