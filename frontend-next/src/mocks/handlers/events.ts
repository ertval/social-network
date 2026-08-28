import { http, HttpResponse } from 'msw';
import type {
  Event,
  GroupEventsResponse,
  EventRSVPsResponse,
} from '@/lib/types';
import { mockGroupEvents, defaultGroupEvents } from '../group-events';
import { mockCurrentUser, allMockUsers } from '../users';
import { getMockUser } from './auth';

export const eventHandlers = [
  http.get('/api/v1/groups/:groupId/events', ({ params }) => {
    const groupId = params.groupId as string;
    const events = mockGroupEvents[groupId] || defaultGroupEvents;
    const response: GroupEventsResponse = {
      events,
    };
    return HttpResponse.json({ data: response });
  }),

  http.post('/api/v1/groups/:groupId/events', async ({ params, request }) => {
    const groupId = params.groupId as string;
    const body = (await request.json().catch(() => ({}))) as {
      title?: string;
      description?: string;
      eventDate?: string;
      options?: string[];
    };
    const creator = getMockUser() || mockCurrentUser;

    const newEvent: Event = {
      id: `evt-${Date.now()}`,
      groupId,
      creatorId: creator.id,
      creator,
      title: body.title || 'New Mock Event',
      description: body.description || 'Event description',
      eventDate: body.eventDate || new Date().toISOString(),
      createdAt: new Date().toISOString(),
      options: (body.options || ['Going', 'Not going']).map((label, idx) => ({
        id: `opt-${idx}`,
        label,
        tally: 0,
      })),
    };

    return HttpResponse.json({ data: newEvent }, { status: 201 });
  }),

  http.put('/api/v1/groups/:groupId/events/:eventId', async ({ params, request }) => {
    const groupId = params.groupId as string;
    const eventId = params.eventId as string;
    const body = (await request.json().catch(() => ({}))) as {
      title?: string;
      description?: string;
      eventDate?: string;
    };
    const creator = getMockUser() || mockCurrentUser;

    const updatedEvent: Event = {
      id: eventId,
      groupId,
      creatorId: creator.id,
      creator,
      title: body.title || 'Updated Event',
      description: body.description || 'Updated description',
      eventDate: body.eventDate || new Date().toISOString(),
      createdAt: new Date().toISOString(),
      options: [
        { id: 'opt-going', label: 'Going', tally: 1 },
        { id: 'opt-not-going', label: 'Not going', tally: 0 },
      ],
    };

    return HttpResponse.json({ data: updatedEvent });
  }),

  http.post('/api/v1/events/:eventId/respond', () => {
    return HttpResponse.json({ data: null });
  }),

  http.get('/api/v1/events/:eventId/rsvps', () => {
    const rsvps: EventRSVPsResponse = {
      options: [
        {
          optionId: 'opt-going',
          optionLabel: 'Going',
          users: [allMockUsers[0], allMockUsers[1]],
        },
        {
          optionId: 'opt-not-going',
          optionLabel: 'Not going',
          users: [allMockUsers[2]],
        },
      ],
    };
    return HttpResponse.json({ data: rsvps });
  }),
];
