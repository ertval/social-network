import { http, HttpResponse } from 'msw';
import type { User } from '@/lib/types';
import { mockCurrentUser, allMockUsers } from '../users';

let currentMockUser: User | null = mockCurrentUser;

export const getMockUser = (): User | null => currentMockUser;

export const setMockUser = (user: User | null): void => {
  currentMockUser = user;
};

export const resetMockAuth = (): void => {
  currentMockUser = mockCurrentUser;
};

export const authHandlers = [
  http.get('/api/v1/me', () => {
    if (!currentMockUser) {
      return HttpResponse.json({ error: 'Unauthorized' }, { status: 401 });
    }
    return HttpResponse.json({ data: currentMockUser });
  }),

  http.post('/api/v1/login/email', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as {
      identifier?: string;
      password?: string;
    };
    if (!body.password || body.password === 'wrong-password')
      return HttpResponse.json({ error: 'invalid credentials' }, { status: 401 });
    const user = allMockUsers.find((u) => u.email === body.identifier) || {
      ...mockCurrentUser,
      email: body.identifier || mockCurrentUser.email,
    };
    currentMockUser = user;
    return HttpResponse.json({
      data: {
        token: 'mock-jwt-token',
        user,
      },
    });
  }),

  http.post('/api/v1/login/username', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as {
      identifier?: string;
      password?: string;
    };
    if (!body.password || body.password === 'wrong-password')
      return HttpResponse.json({ error: 'invalid credentials' }, { status: 401 });
    const user = allMockUsers.find((u) => u.username === body.identifier) || {
      ...mockCurrentUser,
      username: body.identifier || mockCurrentUser.username,
    };
    currentMockUser = user;
    return HttpResponse.json({
      data: {
        token: 'mock-jwt-token',
        user,
      },
    });
  }),

  http.post('/api/v1/register', async ({ request }) => {
    let email = 'newuser@example.com';
    let username = 'newuser';
    let firstName = 'New';
    let lastName = 'User';
    let dateOfBirth = '2000-01-01';
    let nickname: string | undefined;
    let aboutMe: string | undefined;
    let gender: string | undefined;

    const contentType = request.headers.get('content-type') || '';
    if (
      contentType.includes('multipart/form-data') ||
      contentType.includes('application/x-www-form-urlencoded')
    ) {
      const formData = await request.formData();
      email = (formData.get('email') as string) || email;
      username =
        (formData.get('nickname') as string) || (formData.get('username') as string) || username;
      firstName = (formData.get('firstName') as string) || firstName;
      lastName = (formData.get('lastName') as string) || lastName;
      dateOfBirth = (formData.get('dateOfBirth') as string) || dateOfBirth;
      nickname = (formData.get('nickname') as string) || undefined;
      aboutMe = (formData.get('aboutMe') as string) || undefined;
      gender = (formData.get('gender') as string) || undefined;
    } else {
      const body = (await request.json().catch(() => ({}))) as Record<string, string | undefined>;
      email = body.email || email;
      username = body.nickname || body.username || username;
      firstName = body.firstName || firstName;
      lastName = body.lastName || lastName;
      dateOfBirth = body.dateOfBirth || dateOfBirth;
      nickname = body.nickname;
      aboutMe = body.aboutMe;
      gender = body.gender;
    }

    const newUser: User = {
      id: String(Date.now()),
      email,
      username,
      firstName,
      lastName,
      dateOfBirth,
      nickname,
      aboutMe,
      gender,
      isPublic: true,
      avatarUrl: '/images/user-avatar.png',
      createdAt: new Date().toISOString(),
    };

    currentMockUser = newUser;

    return HttpResponse.json(
      {
        data: {
          user: newUser,
          token: 'mock-jwt-token',
        },
      },
      { status: 201 }
    );
  }),

  http.post('/api/v1/logout', () => {
    currentMockUser = null;
    return HttpResponse.json({ data: null });
  }),
];
