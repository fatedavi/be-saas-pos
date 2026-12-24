-- migrate:up
-- PSPDI-9: penguncian login (5 gagal = kunci 15 menit) dan sesi refresh token.
ALTER TABLE users
    ADD COLUMN failed_login_attempts int NOT NULL DEFAULT 0 CHECK (failed_login_attempts >= 0),
    ADD COLUMN locked_until          timestamptz,
    ADD COLUMN must_change_password  char(1) NOT NULL DEFAULT 'N' CHECK (must_change_password IN ('Y', 'N'));

-- Satu baris per refresh token. Token asli tidak pernah disimpan, hanya hash SHA-256 (hex).
-- Tabel ini tidak memakai kolom audit created_by/updated_by/is_active (seperti audit_logs):
-- baris dicabut lewat revoked_at, bukan dinonaktifkan.
CREATE TABLE sessions (
    session_id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            uuid NOT NULL REFERENCES users,
    refresh_token_hash char(64) NOT NULL UNIQUE,
    expires_at         timestamptz NOT NULL,
    revoked_at         timestamptz,
    user_agent         varchar(512),
    ip_address         varchar(45),
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

-- migrate:down
DROP TABLE sessions;
ALTER TABLE users
    DROP COLUMN must_change_password,
    DROP COLUMN locked_until,
    DROP COLUMN failed_login_attempts;
