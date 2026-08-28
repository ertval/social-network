import { describe, it, expect, beforeAll, afterAll, afterEach } from 'vitest';
import { server } from '../server';
import {
  getUserProfile,
  updateProfile,
  toggleProfilePrivacy,
  searchUsers,
  getSuggestedUsers,
  getFeed,
  getUserPosts,
  getPost,
  likePost,
  dislikePost,
  deletePost,
  getComments,
  getComment,
  voteComment,
  deleteComment,
  getGroupPostComments,
  browseGroups,
  getMyGroups,
  getGroup,
  createGroup,
  updateGroup,
  deleteGroup,
  getGroupPosts,
  getGroupMembers,
  inviteToGroup,
  getSentInvitationIds,
  getMyGroupInvitations,
  respondToGroupInvitation,
  requestToJoinGroup,
  getPendingJoinRequests,
  handleJoinRequest,
  leaveGroup,
  getGroupPresence,
  createEvent,
  updateEvent,
  getGroupEvents,
  respondToEvent,
  getEventRSVPs,
  sendFollowRequest,
  handleFollowRequest,
  unfollowUser,
  getFollowers,
  getFollowing,
  getPendingFollowRequests,
  getChats,
  startChat,
  getChatMessages,
  getGroupChatHistory,
  getNotifications,
  getUnreadNotificationCount,
  markNotificationRead,
  markAllNotificationsRead,
} from '@/lib/api';
import { resetMockAuth } from '../handlers/auth';

describe('MSW Domain Handlers', () => {
  beforeAll(() => server.listen({ onUnhandledRequest: 'error' }));
  afterEach(() => {
    server.resetHandlers();
    resetMockAuth();
  });
  afterAll(() => server.close());

  describe('Users API', () => {
    it('fetches user profile by user_id', async () => {
      const profile = await getUserProfile('2');
      expect(profile).toBeDefined();
      expect(profile.id).toBe('2');
      expect(profile.username).toBe('janedoe');
    });

    it('updates user profile', async () => {
      const updated = await updateProfile({ nickname: 'CoolJohn' });
      expect(updated.nickname).toBe('CoolJohn');
    });

    it('toggles profile privacy', async () => {
      await expect(toggleProfilePrivacy(false)).resolves.not.toThrow();
    });

    it('searches users with pagination envelope', async () => {
      const res = await searchUsers('jane');
      expect(res.data).toBeInstanceOf(Array);
      expect(res.totalCount).toBeGreaterThan(0);
    });

    it('gets suggested users', async () => {
      const res = await getSuggestedUsers('1');
      expect(res.data.length).toBeGreaterThan(0);
      expect(res.page).toBe(1);
    });
  });

  describe('Posts (Topics) API', () => {
    it('fetches posts feed with pagination envelope', async () => {
      const feed = await getFeed(1, 10);
      expect(feed.data.length).toBeGreaterThan(0);
      expect(feed.data[0].content).toBeDefined();
    });

    it('fetches user specific posts', async () => {
      const userPosts = await getUserPosts('2');
      expect(userPosts.data).toBeInstanceOf(Array);
    });

    it('fetches single post by id', async () => {
      const post = await getPost(1);
      expect(post.id).toBe('1');
    });

    it('likes and dislikes a post', async () => {
      await expect(likePost(1)).resolves.not.toThrow();
      await expect(dislikePost(1)).resolves.not.toThrow();
    });

    it('deletes a post', async () => {
      await expect(deletePost(1)).resolves.not.toThrow();
    });
  });

  describe('Comments API', () => {
    it('fetches comments for a topic', async () => {
      const comments = await getComments(1);
      expect(comments.length).toBeGreaterThan(0);
      expect(comments[0].content).toBeDefined();
    });

    it('fetches a single comment by id', async () => {
      const comment = await getComment(1);
      expect(comment).toBeDefined();
    });

    it('votes on a comment', async () => {
      await expect(voteComment(1, 1)).resolves.not.toThrow();
    });

    it('deletes a comment', async () => {
      await expect(deleteComment(1)).resolves.not.toThrow();
    });

    it('fetches comments for a group post', async () => {
      const res = await getGroupPostComments('gp1');
      expect(res.data.length).toBeGreaterThan(0);
    });
  });

  describe('Groups API', () => {
    it('browses groups with pagination envelope', async () => {
      const res = await browseGroups();
      expect(res.data.length).toBeGreaterThan(0);
      expect(res.totalCount).toBeGreaterThan(0);
    });

    it('fetches user joined groups', async () => {
      const res = await getMyGroups();
      expect(res.data.length).toBeGreaterThan(0);
    });

    it('fetches single group by id', async () => {
      const group = await getGroup('1');
      expect(group.id).toBe('1');
      expect(group.title).toBe('React Developers');
    });

    it('creates, updates, and deletes a group', async () => {
      const created = await createGroup('New Group', 'Description');
      expect(created.title).toBe('New Group');

      const updated = await updateGroup(created.id, { title: 'Updated Group' });
      expect(updated.title).toBe('Updated Group');

      await expect(deleteGroup(created.id)).resolves.not.toThrow();
    });

    it('fetches group posts and members', async () => {
      const posts = await getGroupPosts('1');
      expect(posts.data.length).toBeGreaterThan(0);

      const members = await getGroupMembers('1');
      expect(members.data.length).toBeGreaterThan(0);
    });

    it('handles invitations and join requests', async () => {
      await expect(inviteToGroup('1', '7')).resolves.not.toThrow();

      const sent = await getSentInvitationIds('1');
      expect(sent).toBeInstanceOf(Array);

      const invitations = await getMyGroupInvitations();
      expect(invitations).toBeInstanceOf(Array);

      const response = await respondToGroupInvitation('1', 'accept');
      expect(response.status).toBeDefined();

      await expect(requestToJoinGroup('2')).resolves.not.toThrow();

      const pendingRequests = await getPendingJoinRequests('1');
      expect(pendingRequests).toBeInstanceOf(Array);

      await expect(handleJoinRequest('req-1', 'accept')).resolves.not.toThrow();
      await expect(leaveGroup('1')).resolves.not.toThrow();
    });

    it('fetches group presence snapshot', async () => {
      const presence = await getGroupPresence('1');
      expect(presence.groupId).toBe('1');
      expect(presence.total).toBeGreaterThan(0);
    });
  });

  describe('Events API', () => {
    it('fetches group events', async () => {
      const res = await getGroupEvents('1');
      expect(res.events.length).toBeGreaterThan(0);
      expect(res.events[0].title).toBeDefined();
    });

    it('creates and updates a group event', async () => {
      const event = await createEvent('1', {
        title: 'Tech Meetup',
        description: 'Deep dive discussion',
        eventDate: '2026-10-01T10:00:00Z',
      });
      expect(event.title).toBe('Tech Meetup');

      const updated = await updateEvent('1', event.id, {
        title: 'Updated Meetup',
        description: 'New details',
        eventDate: '2026-10-01T10:00:00Z',
      });
      expect(updated.title).toBe('Updated Meetup');
    });

    it('responds to event and fetches RSVPs', async () => {
      await expect(respondToEvent('evt1', 'going')).resolves.not.toThrow();
      const rsvps = await getEventRSVPs('evt1');
      expect(rsvps.options).toBeInstanceOf(Array);
    });
  });

  describe('Follow API', () => {
    it('sends follow request, unfollows, and manages requests', async () => {
      const followRes = await sendFollowRequest('2');
      expect(['following', 'pending']).toContain(followRes.status);

      await expect(handleFollowRequest('2', 'accept')).resolves.not.toThrow();
      await expect(handleFollowRequest('2', 'decline')).resolves.not.toThrow();
      await expect(unfollowUser('2')).resolves.not.toThrow();

      const followers = await getFollowers('1');
      expect(followers).toBeInstanceOf(Array);

      const following = await getFollowing('1');
      expect(following).toBeInstanceOf(Array);

      const requests = await getPendingFollowRequests();
      expect(requests).toBeInstanceOf(Array);
    });
  });

  describe('Chat API', () => {
    it('fetches user chats and starts a chat', async () => {
      const chats = await getChats();
      expect(chats).toBeInstanceOf(Array);

      const started = await startChat('2');
      expect(started.id).toBeDefined();

      const messages = await getChatMessages(started.id);
      expect(messages).toBeInstanceOf(Array);

      const groupChat = await getGroupChatHistory('1');
      expect(groupChat).toBeInstanceOf(Array);
    });
  });

  describe('Notifications API', () => {
    it('fetches notifications and unread count, marks as read', async () => {
      const res = await getNotifications();
      expect(res.notifications).toBeInstanceOf(Array);
      expect(res.total).toBeGreaterThanOrEqual(0);

      const count = await getUnreadNotificationCount();
      expect(typeof count.count).toBe('number');

      await expect(markNotificationRead(1)).resolves.not.toThrow();
      await expect(markAllNotificationsRead()).resolves.not.toThrow();
    });
  });
});
