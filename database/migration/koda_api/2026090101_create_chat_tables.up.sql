CREATE TABLE IF NOT EXISTS chat_messages (
    id                UUID        PRIMARY KEY,
    project_id        UUID        NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    sender_id         UUID        NOT NULL REFERENCES users(id),
    sender_name       TEXT        NOT NULL,
    encrypted_content TEXT        NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS chat_mentions (
    id           UUID        PRIMARY KEY,
    message_id   UUID        NOT NULL REFERENCES chat_messages(id) ON DELETE CASCADE,
    mention_type VARCHAR(10) NOT NULL CHECK (mention_type IN ('user', 'request', 'folder')),
    target_id    TEXT        NOT NULL,
    target_name  TEXT        NOT NULL,
    display      TEXT        NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_chat_messages_project_time
    ON chat_messages(project_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_chat_mentions_message
    ON chat_mentions(message_id);
