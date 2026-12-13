-- Composite index for incremental project sync (p.workspace_id = $1 AND p.updated_at > $3)
CREATE INDEX IF NOT EXISTS idx_projects_workspace_updated ON projects(workspace_id, updated_at);

-- Composite index for pending invitation lookups and ordering
CREATE INDEX IF NOT EXISTS idx_workspace_users_pending_invites ON workspace_users(user_id, status, created_at DESC);

-- Composite index for active workspace user listing and counting
CREATE INDEX IF NOT EXISTS idx_workspace_users_workspace_status ON workspace_users(workspace_id, status);

-- Composite index for active session queries and ordering
CREATE INDEX IF NOT EXISTS idx_user_sessions_active ON user_sessions(user_id, expires_at, last_active_at DESC);

-- Composite index for folder ordering and sorting
CREATE INDEX IF NOT EXISTS idx_folders_project_sort_created ON folders(project_id, sort, created_at);

-- Composite index for request ordering and sorting
CREATE INDEX IF NOT EXISTS idx_requests_project_sort_created ON requests(project_id, sort, created_at);
