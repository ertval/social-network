import { authHandlers } from './auth';
import { userHandlers } from './users';
import { postHandlers } from './posts';
import { commentHandlers } from './comments';
import { groupHandlers } from './groups';
import { eventHandlers } from './events';
import { followHandlers } from './follow';
import { chatHandlers } from './chat';
import { notificationHandlers } from './notifications';

export const handlers = [
  ...authHandlers,
  ...userHandlers,
  ...postHandlers,
  ...commentHandlers,
  ...groupHandlers,
  ...eventHandlers,
  ...followHandlers,
  ...chatHandlers,
  ...notificationHandlers,
];

export {
  authHandlers,
  userHandlers,
  postHandlers,
  commentHandlers,
  groupHandlers,
  eventHandlers,
  followHandlers,
  chatHandlers,
  notificationHandlers,
};
