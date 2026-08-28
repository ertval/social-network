import { describe, it, expect, beforeAll, afterAll, afterEach } from 'vitest';
import { server } from '../server';
import {
  getCurrentUser,
  loginEmail,
  loginUsername,
  logout,
  register,
} from '@/lib/api';
import { mockCurrentUser } from '../users';
import { resetMockAuth, setMockUser } from '../handlers/auth';

describe('MSW Auth Handlers & State Management', () => {
  beforeAll(() => server.listen({ onUnhandledRequest: 'error' }));
  afterEach(() => {
    server.resetHandlers();
    resetMockAuth();
  });
  afterAll(() => server.close());

  describe('GET /api/v1/me', () => {
    it('returns current mock user when session is active', async () => {
      const user = await getCurrentUser();
      expect(user).toEqual(mockCurrentUser);
      expect(user.username).toBe('johndoe');
      expect(user.email).toBe('john@example.com');
    });

    it('returns 401 Unauthorized when session is cleared', async () => {
      setMockUser(null);
      await expect(getCurrentUser()).rejects.toThrow('Session expired');
    });
  });

  describe('POST /api/v1/logout', () => {
    it('clears the current user session', async () => {
      expect(await getCurrentUser()).toBeDefined();
      await logout();
      await expect(getCurrentUser()).rejects.toThrow();
    });
  });

  describe('POST /api/v1/login/email', () => {
    it('authenticates with email and updates current mock user', async () => {
      setMockUser(null);
      const res = await loginEmail('jane@example.com', 'password123');
      expect(res.user.email).toBe('jane@example.com');
      expect(res.token).toBeDefined();

      const me = await getCurrentUser();
      expect(me.email).toBe('jane@example.com');
    });

    it('falls back to default mock user if email not in fixtures', async () => {
      setMockUser(null);
      const res = await loginEmail('custom@example.com', 'password123');
      expect(res.user.email).toBe('custom@example.com');
      expect(res.token).toBeDefined();

      const me = await getCurrentUser();
      expect(me.email).toBe('custom@example.com');
    });
  });

  describe('POST /api/v1/login/username', () => {
    it('authenticates with username and updates current mock user', async () => {
      setMockUser(null);
      const res = await loginUsername('bobsmith', 'password123');
      expect(res.user.username).toBe('bobsmith');
      expect(res.token).toBeDefined();

      const me = await getCurrentUser();
      expect(me.username).toBe('bobsmith');
    });
  });

  describe('POST /api/v1/register', () => {
    it('registers a new user and updates session', async () => {
      setMockUser(null);
      await register({
        email: 'newuser@example.com',
        password: 'Password123!',
        firstName: 'New',
        lastName: 'User',
        nickname: 'newbie',
        dateOfBirth: '2000-01-01',
        gender: 'other',
        aboutMe: 'Hello world',
      });

      const me = await getCurrentUser();
      expect(me.email).toBe('newuser@example.com');
      expect(me.firstName).toBe('New');
      expect(me.lastName).toBe('User');
    });
  });
});
