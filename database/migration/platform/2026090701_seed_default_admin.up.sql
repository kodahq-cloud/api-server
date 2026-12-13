INSERT INTO admins (id, name, email, password, role, is_active)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'Super Admin',
    'sa@kodahq.cloud',
    '$2b$10$bFOny39i3AHJv./B/sCEAeuOOtbMtjP6iRdw6rcV1vnyilPf7TyOa',
    'superadmin',
    TRUE
)
ON CONFLICT (email) DO NOTHING;
