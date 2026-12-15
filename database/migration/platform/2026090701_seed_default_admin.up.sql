INSERT INTO admins (id, name, email, password, role, is_active)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'Super Admin',
    'tss@kodahq.cloud',
    '$2b$10$SqwOMpXCQf9xxQt24JPLV.gJ2IhZGMuSI9MlN9Q3jjA3YdFz.dnmu',
    'superadmin',
    TRUE
)
ON CONFLICT (email) DO NOTHING;
