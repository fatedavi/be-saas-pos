-- migrate:up
-- 1) Validasi dipindah ke BE: hapus CHECK dari migrasi 007.
ALTER TABLE merchants
    DROP CONSTRAINT merchants_branch_master_check,
    DROP CONSTRAINT merchants_queue_prefix_format_check,
    DROP CONSTRAINT merchants_slug_format_check;

-- 2) Master data status merchant. Perilaku dibaca BE dari flag, bukan dari teks status.
CREATE TABLE merchant_statuses (
    status_code          varchar(30) PRIMARY KEY,
    name                 varchar(100) NOT NULL,
    description          varchar,
    allow_login          char(1) NOT NULL DEFAULT 'Y' CHECK (allow_login IN ('Y', 'N')),
    show_public          char(1) NOT NULL DEFAULT 'Y' CHECK (show_public IN ('Y', 'N')),
    selectable_on_create char(1) NOT NULL DEFAULT 'N' CHECK (selectable_on_create IN ('Y', 'N')),
    sort_order           int NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid,
    is_active  char(1) NOT NULL DEFAULT 'Y' CHECK (is_active IN ('Y', 'N'))
);

INSERT INTO merchant_statuses (status_code, name, description, allow_login, show_public, selectable_on_create, sort_order) VALUES
    ('TRIAL',     'Percobaan',    'Masa percobaan',                          'Y', 'Y', 'Y', 1),
    ('ACTIVE',    'Aktif',        'Berlangganan aktif',                      'Y', 'Y', 'Y', 2),
    ('GRACE',     'Grace Period', 'Masa tenggang setelah periode berakhir',  'Y', 'Y', 'N', 3),
    ('SUSPENDED', 'Ditangguhkan', 'Login dan halaman publik ditolak',        'N', 'N', 'N', 4);

ALTER TABLE merchants
    ADD CONSTRAINT merchants_status_fkey FOREIGN KEY (status) REFERENCES merchant_statuses (status_code);

-- 3) Aturan validasi yang dibaca BE dari system_configs (bisa diubah tanpa deploy;
--    BE memuat ulang paling lambat 1 menit kemudian).
INSERT INTO system_configs (config_key, config_value) VALUES
    ('merchant.slug.pattern',            '^[a-z0-9]+(-[a-z0-9]+)*$'),
    ('merchant.slug.min_length',         '3'),
    ('merchant.slug.max_length',         '50'),
    ('merchant.slug.reserved',           'api,admin,public,platform,health,healthz,auth,static,assets,www'),
    ('password.min_length',              '10'),
    ('password.max_length',              '128'),
    ('auth.max_failed_attempts',         '5'),
    ('auth.lock_duration_minutes',       '15')
ON CONFLICT (config_key) DO NOTHING;

-- migrate:down
DELETE FROM system_configs WHERE config_key IN (
    'merchant.slug.pattern', 'merchant.slug.min_length', 'merchant.slug.max_length', 'merchant.slug.reserved',
    'password.min_length', 'password.max_length', 'auth.max_failed_attempts', 'auth.lock_duration_minutes');
ALTER TABLE merchants DROP CONSTRAINT merchants_status_fkey;
DROP TABLE merchant_statuses;
ALTER TABLE merchants
    ADD CONSTRAINT merchants_slug_format_check
        CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) BETWEEN 3 AND 50),
    ADD CONSTRAINT merchants_queue_prefix_format_check
        CHECK (queue_prefix IS NULL OR queue_prefix ~ '^[A-Z0-9]{1,10}$'),
    ADD CONSTRAINT merchants_branch_master_check
        CHECK ((is_branch = 'Y') = (master_branch_id IS NOT NULL));
