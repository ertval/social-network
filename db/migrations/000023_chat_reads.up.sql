-- 000023_chat_reads.up.sql

CREATE TABLE IF NOT EXISTS chat_reads (
    chat_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    last_read_message_id INTEGER,
    last_read_at TIMESTAMP,
    unread_count INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMP,
    PRIMARY KEY(chat_id, user_id),
    FOREIGN KEY(chat_id) REFERENCES chats(id) ON DELETE CASCADE,
    FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);