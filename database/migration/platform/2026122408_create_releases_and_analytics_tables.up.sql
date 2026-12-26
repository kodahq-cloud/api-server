CREATE TABLE IF NOT EXISTS public.app_releases (
    id UUID PRIMARY KEY,
    product_id UUID NOT NULL REFERENCES public.products(id) ON UPDATE CASCADE ON DELETE CASCADE,
    version VARCHAR(50) NOT NULL,
    title VARCHAR(255) NOT NULL,
    changelog TEXT NOT NULL,
    is_latest BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    released_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT app_releases_product_id_version_key UNIQUE (product_id, version)
);

CREATE INDEX IF NOT EXISTS idx_app_releases_product_id ON public.app_releases(product_id);
CREATE INDEX IF NOT EXISTS idx_app_releases_is_latest ON public.app_releases(is_latest);
CREATE INDEX IF NOT EXISTS idx_app_releases_version ON public.app_releases(version);
CREATE INDEX IF NOT EXISTS idx_app_releases_status ON public.app_releases(status);
CREATE INDEX IF NOT EXISTS idx_app_releases_released_at ON public.app_releases(released_at DESC);

CREATE TABLE IF NOT EXISTS public.app_release_downloads (
    id UUID PRIMARY KEY,
    release_id UUID NOT NULL REFERENCES public.app_releases(id) ON DELETE CASCADE,
    platform VARCHAR(20) NOT NULL,
    arch VARCHAR(20) NOT NULL,
    package_type VARCHAR(20) NOT NULL,
    file_name VARCHAR(255) NOT NULL,
    download_url TEXT NOT NULL,
    file_size_bytes BIGINT NOT NULL DEFAULT 0,
    checksum_sha256 VARCHAR(64) NOT NULL DEFAULT '',
    download_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_release_downloads_release_id ON public.app_release_downloads(release_id);
CREATE INDEX IF NOT EXISTS idx_app_release_downloads_platform ON public.app_release_downloads(platform);

CREATE TABLE IF NOT EXISTS public.app_release_histories (
    id UUID PRIMARY KEY,
    release_id UUID NOT NULL REFERENCES public.app_releases(id) ON DELETE CASCADE,
    from_status VARCHAR(20) NOT NULL DEFAULT '',
    to_status VARCHAR(20) NOT NULL,
    action VARCHAR(30) NOT NULL,
    actor_id UUID NULL,
    actor_name VARCHAR(255) NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_release_histories_release_id ON public.app_release_histories(release_id, created_at DESC);

CREATE TABLE IF NOT EXISTS public.web_visitor_sessions (
    id UUID PRIMARY KEY,
    session_id VARCHAR(128) NOT NULL,
    visit_date DATE NOT NULL DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date,
    last_path VARCHAR(255) NOT NULL DEFAULT '/',
    user_agent TEXT NOT NULL DEFAULT '',
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (session_id, visit_date)
);

CREATE INDEX IF NOT EXISTS idx_web_visitor_sessions_visit_date ON public.web_visitor_sessions(visit_date);
CREATE INDEX IF NOT EXISTS idx_web_visitor_sessions_last_seen_at ON public.web_visitor_sessions(last_seen_at DESC);

CREATE TABLE IF NOT EXISTS public.app_release_download_events (
    id UUID PRIMARY KEY,
    download_id UUID NOT NULL REFERENCES public.app_release_downloads(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_release_download_events_created_at ON public.app_release_download_events(created_at);

CREATE TABLE IF NOT EXISTS public.desktop_active_sessions (
    id UUID PRIMARY KEY,
    client_id VARCHAR(128) NOT NULL,
    visit_date DATE NOT NULL DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date,
    app_version VARCHAR(50) NOT NULL DEFAULT '',
    platform VARCHAR(50) NOT NULL DEFAULT '',
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (client_id, visit_date)
);

CREATE INDEX IF NOT EXISTS idx_desktop_active_sessions_visit_date ON public.desktop_active_sessions(visit_date);
CREATE INDEX IF NOT EXISTS idx_desktop_active_sessions_last_seen_at ON public.desktop_active_sessions(last_seen_at DESC);
