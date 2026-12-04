CREATE TABLE IF NOT EXISTS project_activities (
    id           UUID        PRIMARY KEY,
    workspace_id UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id   UUID        NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    entity_type  VARCHAR(20) NOT NULL CHECK (entity_type IN ('request', 'folder', 'environment', 'collection')),
    entity_id    UUID,
    action       VARCHAR(20) NOT NULL CHECK (action IN ('created', 'updated', 'deleted', 'imported')),
    entity_name  TEXT,
    details      TEXT,
    actor_id     UUID        NOT NULL REFERENCES users(id),
    actor_name   TEXT        NOT NULL,
    occurred_at  TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_project_activities_project_created
    ON project_activities(project_id, created_at, id);
CREATE INDEX IF NOT EXISTS idx_project_activities_project_occurred
    ON project_activities(project_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_project_activities_workspace_occurred
    ON project_activities(workspace_id, occurred_at);
