# Frontend ↔ Backend Synchronization Mismatches

> Audit of request/response contracts between `frontend-next/src/lib/api.ts`
> and backend handlers in `internal/*/transport/` and `services/notifications/`.
>
> **Status: 100% RESOLVED.** All frontend-backend synchronization mismatches have been resolved and verified. Zero open mismatches remain.

---

## Resolved Synchronization Items

All identified contract, route, payload, and behavior mismatches across domains have been resolved:

### 1. Authentication & User Profile
- **Registration**: Date of Birth validation and formatting synchronized.
- **Login**: Returns full user profile entity + sets secure session cookie.
- **Current User (`/me`)**: Returns full authenticated user model via `userResponse`.
- **Profile Details (`GET /user/profile`)**: Returns full user details including `followersCount`, `followingCount`, `isFollowing`, and enforces privacy locks for non-followers.
- **User Discovery (`GET /users`)**: SQL LIKE query filtering + standard flat `PaginatedResponse<User>`.

### 2. Topics, Feeds & Privacy Scopes
- **Topic Payloads**: String ID formatting, nested `user` author objects, `imageUrl` attachments, and `commentsCount` projections.
- **Visibility Scopes**: `public`, `almost_private` (followers-only), and `private` (custom user list) strictly enforced.
- **Voting**: Vote toggle queries and payload responses synchronized.

### 3. Comments & Reactions
- **Comment Creation (`POST /comments/create`, `POST /groups/posts/{postId}/comments`)**: Multipart form data supporting optional image attachments with MIME magic-byte verification, stored and served via `imageUrl`.
- **Comment Votes (`GET /comments/topic/votes`, `POST /comments/vote?id={id}`)**: Real-time vote tallies (`upvoteCount`, `downvoteCount`, `voteScore`, `userVote`).
- **Inline Comments**: Seamless expandable/collapsible comments on group feeds and general topics.

### 4. Groups & Communities
- **Group Creation & Listing (`POST /groups`, `GET /groups`)**: Full metadata returned with creator info, membership status (`membershipStatus` in list + detail views), and `membersCount`.
- **Live Search (`GroupSearchBar`)**: Real-time search against backend SQL LIKE filter on title/description.
- **Group Invitations**: Members can invite users; invitees can accept or decline via `POST /groups/{groupId}/invite/respond`; pending invites listed in `GET /groups/invitations/pending`. Direct creator invitations accept immediately; member invitations transition to pending creator review.
- **Join Requests**: Group creators review and approve/decline join requests (`GET /groups/{groupId}/requests/pending`, `POST /groups/{groupId}/join/respond`).
- **Group Management**: Edit (`PUT /groups/{groupId}`) and cascade delete (`DELETE /groups/{groupId}`) restricted to creator/admin.

### 5. Events & RSVP Tracking
- **Event Creation (`CreateEventForm`)**: Validated options (`['Going', 'Not going']`) with backend error propagation.
- **Event Management**: Creator-only edit (`PUT /groups/{groupId}/events/{eventId}`).
- **RSVPs**: Real-time option tallies and lazily-fetched attendee lists (`GET /events/{eventId}/rsvps`).

### 6. Chat & Real-Time Presence
- **Conversations & History**: CamelCase JSON schemas, string IDs, nested sender envelopes, and private chat type declarations.
- **Follow-Gate Enforcement**: Follow check enforced on direct messaging initialization.
- **WebSocket Hub (`internal/core/realtime`)**: Live bi-directional messaging, presence tracking, and typing indicators.

### 7. Follow System & Privacy
- **Follow Actions (`POST /follow`)**: Returns explicit state (`{ "status": "following" }` for public profiles, `{ "status": "pending" }` for private profiles).
- **Followers / Following Lists (`GET /follow/followers`, `GET /follow/following`)**: Returns enriched `User[]` objects rather than raw ID pairs.
- **Follow Request Review (`GET /follow/requests`, `POST /follow/respond`)**: Accept/Decline workflows with instant state update.

### 8. Common Pagination Envelope
- **Unified Schema**: All paginated endpoints (`/users`, `/groups`, group posts/members/comments, topic feeds) return a flat envelope:
  ```json
  {
    "data": [...],
    "page": 1,
    "pageSize": 10,
    "totalCount": 42,
    "totalPages": 5
  }
  ```

---

## Summary & Verification

All contracts between frontend and backend match cleanly across types, models, routes, and responses. There are no remaining synchronization blockers.
