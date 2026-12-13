CREATE TABLE IF NOT EXISTS feedbacks (
    id            UUID        PRIMARY KEY,
    user_id       UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject       TEXT        NOT NULL,
    status        VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'done')),
    os            TEXT        NOT NULL DEFAULT '',
    os_version    TEXT        NOT NULL DEFAULT '',
    linux_distro  TEXT        NOT NULL DEFAULT '',
    hardware_info TEXT        NOT NULL DEFAULT '',
    app_version   TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS feedback_messages (
    id          UUID        PRIMARY KEY,
    feedback_id UUID        NOT NULL REFERENCES feedbacks(id) ON DELETE CASCADE,
    sender_type VARCHAR(10) NOT NULL CHECK (sender_type IN ('user', 'admin')),
    sender_id   UUID        NOT NULL,
    sender_name TEXT        NOT NULL DEFAULT '',
    message     TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_feedbacks_status_created_at
    ON feedbacks(status, created_at ASC);

CREATE INDEX IF NOT EXISTS idx_feedbacks_user_id_updated_at
    ON feedbacks(user_id, updated_at DESC);

CREATE INDEX IF NOT EXISTS idx_feedback_messages_feedback_id_created_at
    ON feedback_messages(feedback_id, created_at ASC);
