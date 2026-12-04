CREATE TABLE IF NOT EXISTS app_releases (
    id UUID PRIMARY KEY,
    version VARCHAR(50) NOT NULL UNIQUE,
    title VARCHAR(255) NOT NULL,
    changelog TEXT NOT NULL,
    is_latest BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(20) NOT NULL DEFAULT 'published',
    released_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_releases_is_latest ON app_releases(is_latest);
CREATE INDEX IF NOT EXISTS idx_app_releases_version ON app_releases(version);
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

-- Seed Initial Releases Data
INSERT INTO app_releases (id, version, title, changelog, is_latest, status, released_at)
VALUES 
(
    '01916fa0-7d3b-7000-8000-000000000001',
    '1.1.10',
    'Koda API Desktop v1.1.10 - Realtime Workspace & gRPC Sync',
    '### What''s New in v1.1.10
- **Realtime Workspace Sync**: Seamless multi-device synchronization powered by high-efficiency gRPC protocol.
- **Enhanced Dark & Blue Theme**: Refined UI contrast and typography aligned with developer workflows.
- **Improved Performance**: Reduced memory footprint using Go + Wails native bindings.
- **Bug Fixes**: Resolved intermittent session refresh token expiration in offline mode.',
    TRUE,
    'published',
    CURRENT_TIMESTAMP
),
(
    '01916fa0-7d3b-7000-8000-000000000002',
    '1.1.9',
    'Koda API Desktop v1.1.9 - Environment Variables & Multi-Tab Testing',
    '### What''s New in v1.1.9
- **Environment Management**: Added support for global and workspace-scoped variables.
- **Multi-Tab API Runner**: Execute concurrent HTTP and gRPC requests with separate consoles.
- **Export & Import**: Export collections to JSON and Postman compatible formats.',
    FALSE,
    'published',
    CURRENT_TIMESTAMP - INTERVAL '14 days'
)
ON CONFLICT (version) DO NOTHING;

-- Seed Downloads for v1.1.10 (Latest)
INSERT INTO app_release_downloads (id, release_id, platform, arch, package_type, file_name, download_url, file_size_bytes, checksum_sha256)
VALUES
-- Windows
(
    '01916fa0-7d3b-7000-8000-000000000011',
    '01916fa0-7d3b-7000-8000-000000000001',
    'windows',
    'x64',
    'exe',
    'Koda-API-Setup-1.1.10.exe',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.10/Koda-API-Setup-1.1.10.exe',
    68420000,
    '8f481358d24982a1705e493b827e1f13b169ae5313936657924efbbbb76c49be'
),
(
    '01916fa0-7d3b-7000-8000-000000000012',
    '01916fa0-7d3b-7000-8000-000000000001',
    'windows',
    'x64',
    'msi',
    'Koda-API-1.1.10.msi',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.10/Koda-API-1.1.10.msi',
    71250000,
    'a5b481358d24982a1705e493b827e1f13b169ae5313936657924efbbbb76c49c'
),
-- macOS
(
    '01916fa0-7d3b-7000-8000-000000000013',
    '01916fa0-7d3b-7000-8000-000000000001',
    'macos',
    'arm64',
    'dmg',
    'Koda-API-1.1.10-arm64.dmg',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.10/Koda-API-1.1.10-arm64.dmg',
    69800000,
    'b4c481358d24982a1705e493b827e1f13b169ae5313936657924efbbbb76c49d'
),
(
    '01916fa0-7d3b-7000-8000-000000000014',
    '01916fa0-7d3b-7000-8000-000000000001',
    'macos',
    'x64',
    'dmg',
    'Koda-API-1.1.10-x64.dmg',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.10/Koda-API-1.1.10-x64.dmg',
    72300000,
    'c3d481358d24982a1705e493b827e1f13b169ae5313936657924efbbbb76c49e'
),
(
    '01916fa0-7d3b-7000-8000-000000000015',
    '01916fa0-7d3b-7000-8000-000000000001',
    'macos',
    'universal',
    'dmg',
    'Koda-API-1.1.10-Universal.dmg',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.10/Koda-API-1.1.10-Universal.dmg',
    94200000,
    'd2e481358d24982a1705e493b827e1f13b169ae5313936657924efbbbb76c49f'
),
-- Linux
(
    '01916fa0-7d3b-7000-8000-000000000016',
    '01916fa0-7d3b-7000-8000-000000000001',
    'linux',
    'x64',
    'appimage',
    'Koda-API-1.1.10.AppImage',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.10/Koda-API-1.1.10.AppImage',
    81100000,
    'e1f481358d24982a1705e493b827e1f13b169ae5313936657924efbbbb76c49a'
),
(
    '01916fa0-7d3b-7000-8000-000000000017',
    '01916fa0-7d3b-7000-8000-000000000001',
    'linux',
    'x64',
    'deb',
    'koda-api_1.1.10_amd64.deb',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.10/koda-api_1.1.10_amd64.deb',
    63400000,
    'f0a481358d24982a1705e493b827e1f13b169ae5313936657924efbbbb76c49b'
),
(
    '01916fa0-7d3b-7000-8000-000000000018',
    '01916fa0-7d3b-7000-8000-000000000001',
    'linux',
    'arm64',
    'deb',
    'koda-api_1.1.10_arm64.deb',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.10/koda-api_1.1.10_arm64.deb',
    61800000,
    'a9b481358d24982a1705e493b827e1f13b169ae5313936657924efbbbb76c49c'
)
ON CONFLICT (id) DO NOTHING;

-- Seed Downloads for v1.1.9 (Previous Version)
INSERT INTO app_release_downloads (id, release_id, platform, arch, package_type, file_name, download_url, file_size_bytes, checksum_sha256)
VALUES
(
    '01916fa0-7d3b-7000-8000-000000000021',
    '01916fa0-7d3b-7000-8000-000000000002',
    'windows',
    'x64',
    'exe',
    'Koda-API-Setup-1.1.9.exe',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.9/Koda-API-Setup-1.1.9.exe',
    67500000,
    '112233445566778899aabbccddeeff00112233445566778899aabbccddeeff00'
),
(
    '01916fa0-7d3b-7000-8000-000000000022',
    '01916fa0-7d3b-7000-8000-000000000002',
    'macos',
    'universal',
    'dmg',
    'Koda-API-1.1.9-Universal.dmg',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.9/Koda-API-1.1.9-Universal.dmg',
    92800000,
    '2233445566778899aabbccddeeff00112233445566778899aabbccddeeff0011'
),
(
    '01916fa0-7d3b-7000-8000-000000000023',
    '01916fa0-7d3b-7000-8000-000000000002',
    'linux',
    'x64',
    'appimage',
    'Koda-API-1.1.9.AppImage',
    'https://github.com/kodahq-cloud/api/releases/download/v1.1.9/Koda-API-1.1.9.AppImage',
    79400000,
    '33445566778899aabbccddeeff00112233445566778899aabbccddeeff001122'
)
ON CONFLICT (id) DO NOTHING;
