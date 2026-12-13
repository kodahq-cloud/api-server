CREATE TABLE IF NOT EXISTS app_releases (
    id UUID PRIMARY KEY,
    version VARCHAR(50) NOT NULL UNIQUE,
    title VARCHAR(255) NOT NULL,
    changelog TEXT NOT NULL,
    is_latest BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    released_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_releases_is_latest ON app_releases(is_latest);
CREATE INDEX IF NOT EXISTS idx_app_releases_version ON app_releases(version);
CREATE INDEX IF NOT EXISTS idx_app_releases_status ON app_releases(status);
CREATE INDEX IF NOT EXISTS idx_app_releases_released_at ON app_releases(released_at DESC);

CREATE TABLE IF NOT EXISTS app_release_downloads (
    id UUID PRIMARY KEY,
    release_id UUID NOT NULL REFERENCES app_releases(id) ON DELETE CASCADE,
    platform VARCHAR(20) NOT NULL, -- 'windows', 'macos', 'linux'
    arch VARCHAR(20) NOT NULL, -- 'x64', 'arm64', 'universal'
    package_type VARCHAR(20) NOT NULL, -- 'exe', 'msi', 'dmg', 'pkg', 'deb', 'appimage', 'tar.gz'
    file_name VARCHAR(255) NOT NULL,
    download_url TEXT NOT NULL,
    file_size_bytes BIGINT NOT NULL DEFAULT 0,
    checksum_sha256 VARCHAR(64) DEFAULT '',
    download_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_release_downloads_release_id ON app_release_downloads(release_id);
CREATE INDEX IF NOT EXISTS idx_app_release_downloads_platform ON app_release_downloads(platform);

CREATE TABLE IF NOT EXISTS app_release_histories (
    id UUID PRIMARY KEY,
    release_id UUID NOT NULL REFERENCES app_releases(id) ON DELETE CASCADE,
    from_status VARCHAR(20) NOT NULL DEFAULT '',
    to_status VARCHAR(20) NOT NULL,
    action VARCHAR(30) NOT NULL,
    actor_id UUID NULL,
    actor_name VARCHAR(255) NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_release_histories_release_id
    ON app_release_histories(release_id, created_at DESC);
