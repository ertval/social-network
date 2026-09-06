-- 000012_group_join_requests.up.sql

CREATE TABLE IF NOT EXISTS group_join_requests (
    id TEXT NOT NULL,
    group_id TEXT NOT NULL,
    requester_id TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(id),
    FOREIGN KEY(group_id) REFERENCES groups(id) ON DELETE CASCADE,
    FOREIGN KEY(requester_id) REFERENCES users(id) ON DELETE CASCADE
);