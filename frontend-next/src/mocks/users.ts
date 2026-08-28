import type { User } from '@/lib/types';

export const mockCurrentUser: User = {
  id: '1',
  email: 'john@example.com',
  username: 'johndoe',
  firstName: 'John',
  lastName: 'Doe',
  dateOfBirth: '1995-03-15',
  avatarUrl: '/images/user-avatar.png',
  isPublic: true,
  createdAt: '2024-01-15T10:30:00Z',
};

export const suggestedUsers: User[] = [
  {
    id: '2',
    email: 'jane@example.com',
    username: 'janedoe',
    firstName: 'Jane',
    lastName: 'Doe',
    dateOfBirth: '1996-07-22',
    avatarUrl: '/images/user-avatar.png',
    isPublic: true,
    createdAt: '2024-02-01T08:15:00Z',
  },
  {
    id: '3',
    email: 'bob@example.com',
    username: 'bobsmith',
    firstName: 'Bob',
    lastName: 'Smith',
    dateOfBirth: '1994-11-08',
    avatarUrl: '/images/user-avatar.png',
    isPublic: false,
    createdAt: '2024-01-20T14:45:00Z',
  },
  {
    id: '4',
    email: 'alice@example.com',
    username: 'alicej',
    firstName: 'Alice',
    lastName: 'Johnson',
    dateOfBirth: '1997-04-30',
    avatarUrl: '/images/user-avatar.png',
    isPublic: true,
    createdAt: '2024-03-10T09:00:00Z',
  },
  {
    id: '5',
    email: 'mike@example.com',
    username: 'mikew',
    firstName: 'Mike',
    lastName: 'Wilson',
    dateOfBirth: '1993-12-14',
    avatarUrl: '/images/user-avatar.png',
    isPublic: true,
    createdAt: '2024-02-15T16:30:00Z',
  },
  {
    id: '6',
    email: 'sarah@example.com',
    username: 'sarahc',
    firstName: 'Sarah',
    lastName: 'Connor',
    dateOfBirth: '1998-09-03',
    avatarUrl: '/images/user-avatar.png',
    isPublic: false,
    createdAt: '2024-03-01T11:20:00Z',
  },
];

export const searchResults: User[] = [
  {
    id: '7',
    email: 'chris@example.com',
    username: 'chrisp',
    firstName: 'Chris',
    lastName: 'Pratt',
    dateOfBirth: '1992-05-18',
    avatarUrl: '/images/user-avatar.png',
    isPublic: true,
    createdAt: '2024-01-10T13:00:00Z',
  },
  {
    id: '8',
    email: 'emma@example.com',
    username: 'emmaw',
    firstName: 'Emma',
    lastName: 'Watson',
    dateOfBirth: '1995-08-25',
    avatarUrl: '/images/user-avatar.png',
    isPublic: true,
    createdAt: '2024-02-28T10:10:00Z',
  },
];

export const allMockUsers: User[] = [
  mockCurrentUser,
  ...suggestedUsers,
  ...searchResults,
];
