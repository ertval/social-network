import { http, HttpResponse } from 'msw';
import type { Notification, NotificationsResponse } from '@/lib/types';
import { suggestedUsers } from '../users';

const mockNotificationsList: Notification[] = [
  {
    id: 1,
    recipient_id: '1',
    type: 'follow',
    resource_type: 'user',
    resource_id: '2',
    actor_id: '2',
    actor_name: `${suggestedUsers[0].firstName} ${suggestedUsers[0].lastName}`,
    actor_avatar: suggestedUsers[0].avatarUrl || '',
    content_text: 'started following you',
    image_url: '',
    join_request_id: '',
    event_id: '',
    is_read: false,
    created_at: new Date(Date.now() - 3600000).toISOString(),
    deleted: false,
  },
  {
    id: 2,
    recipient_id: '1',
    type: 'like',
    resource_type: 'topic',
    resource_id: '1',
    actor_id: '3',
    actor_name: `${suggestedUsers[1].firstName} ${suggestedUsers[1].lastName}`,
    actor_avatar: suggestedUsers[1].avatarUrl || '',
    content_text: 'liked your post',
    image_url: '',
    join_request_id: '',
    event_id: '',
    is_read: true,
    created_at: new Date(Date.now() - 86400000).toISOString(),
    deleted: false,
  },
];

export const notificationHandlers = [
  http.get('/notifications-api/api/v1/notifications', () => {
    const response: NotificationsResponse = {
      notifications: mockNotificationsList,
      total: mockNotificationsList.length,
    };
    return HttpResponse.json({ data: response });
  }),

  http.get('/notifications-api/api/v1/notifications/unread-count', () => {
    const unread = mockNotificationsList.filter((n) => !n.is_read).length;
    return HttpResponse.json({ data: { count: unread } });
  }),

  http.patch('/notifications-api/api/v1/notifications/read', ({ request }) => {
    const url = new URL(request.url);
    const id = parseInt(url.searchParams.get('id') || '0', 10);
    const notif = mockNotificationsList.find((n) => n.id === id);
    if (notif) {
      notif.is_read = true;
    }
    return HttpResponse.json({ data: null });
  }),

  http.patch('/notifications-api/api/v1/notifications/read-all', () => {
    mockNotificationsList.forEach((n) => {
      n.is_read = true;
    });
    return HttpResponse.json({ data: null });
  }),
];
