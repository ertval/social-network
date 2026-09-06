-- 000004_topic_allowed_users.up.sql

CREATE TABLE IF NOT EXISTS topic_allowed_users (
    topic_id INTEGER NOT NULL,
    user_id TEXT NOT NULL,
    PRIMARY KEY(topic_id, user_id),
    FOREIGN KEY(topic_id) REFERENCES topics(id) ON DELETE CASCADE,
    FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);