CREATE TABLE IF NOT EXISTS api.projects (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES api.workspaces(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_projects_workspace_id ON api.projects(workspace_id);
CREATE INDEX IF NOT EXISTS idx_projects_status ON api.projects(status);
CREATE INDEX IF NOT EXISTS idx_projects_workspace_updated ON api.projects(workspace_id, updated_at);

CREATE TABLE IF NOT EXISTS api.project_users (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES api.projects(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    role VARCHAR(20) NOT NULL DEFAULT 'member',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_project_user UNIQUE (project_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_project_users_project_id ON api.project_users(project_id);
CREATE INDEX IF NOT EXISTS idx_project_users_user_id ON api.project_users(user_id);

CREATE TABLE IF NOT EXISTS api.environments (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES api.projects(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    color VARCHAR(50) NOT NULL DEFAULT '#00d85e',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_environments_project_id ON api.environments(project_id);

CREATE TABLE IF NOT EXISTS api.environment_values (
    id UUID PRIMARY KEY,
    env_id UUID NOT NULL REFERENCES api.environments(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    value TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_environment_values_env_id ON api.environment_values(env_id);

CREATE TABLE IF NOT EXISTS api.folders (
    id UUID PRIMARY KEY,
    parent_id UUID REFERENCES api.folders(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES api.projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    sort INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_folders_project_id ON api.folders(project_id);
CREATE INDEX IF NOT EXISTS idx_folders_parent_id ON api.folders(parent_id);
CREATE INDEX IF NOT EXISTS idx_folders_project_sort ON api.folders(project_id, sort);
CREATE INDEX IF NOT EXISTS idx_folders_project_sort_created ON api.folders(project_id, sort, created_at);

CREATE TABLE IF NOT EXISTS api.requests (
    id UUID PRIMARY KEY,
    folder_id UUID REFERENCES api.folders(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES api.projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    type VARCHAR(20) NOT NULL CHECK (type IN ('rest', 'graphql', 'grpc', 'websocket')),
    config TEXT,
    sort INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_requests_project_id ON api.requests(project_id);
CREATE INDEX IF NOT EXISTS idx_requests_folder_id ON api.requests(folder_id);
CREATE INDEX IF NOT EXISTS idx_requests_project_sort ON api.requests(project_id, sort);
CREATE INDEX IF NOT EXISTS idx_requests_project_sort_created ON api.requests(project_id, sort, created_at);

CREATE TABLE IF NOT EXISTS api.chat_messages (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES api.projects(id) ON DELETE CASCADE,
    sender_id UUID NOT NULL REFERENCES public.users(id),
    sender_name TEXT NOT NULL,
    encrypted_content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_chat_messages_project_time ON api.chat_messages(project_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS api.chat_mentions (
    id UUID PRIMARY KEY,
    message_id UUID NOT NULL REFERENCES api.chat_messages(id) ON DELETE CASCADE,
    mention_type VARCHAR(10) NOT NULL CHECK (mention_type IN ('user', 'request', 'folder')),
    target_id TEXT NOT NULL,
    target_name TEXT NOT NULL,
    display TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_chat_mentions_message ON api.chat_mentions(message_id);

CREATE TABLE IF NOT EXISTS api.project_activities (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES api.workspaces(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES api.projects(id) ON DELETE CASCADE,
    entity_type VARCHAR(20) NOT NULL CHECK (entity_type IN ('request', 'folder', 'environment', 'collection')),
    entity_id UUID,
    action VARCHAR(20) NOT NULL CHECK (action IN ('created', 'updated', 'deleted', 'imported')),
    entity_name TEXT,
    details TEXT,
    actor_id UUID NOT NULL REFERENCES public.users(id),
    actor_name TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_project_activities_project_created ON api.project_activities(project_id, created_at, id);
CREATE INDEX IF NOT EXISTS idx_project_activities_project_occurred ON api.project_activities(project_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_project_activities_workspace_occurred ON api.project_activities(workspace_id, occurred_at);

CREATE TABLE IF NOT EXISTS api.test_suites (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES api.projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    config TEXT,
    sort INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_test_suites_project_id ON api.test_suites(project_id);
CREATE INDEX IF NOT EXISTS idx_test_suites_project_sort ON api.test_suites(project_id, sort);
