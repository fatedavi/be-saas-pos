-- migrate:up
-- PSPDI-7: sidebar butuh rute dan urutan; audit log butuh merchant dan objek yang diubah.

ALTER TABLE menus
    ADD COLUMN path       varchar(200),
    ADD COLUMN icon       varchar(50),
    ADD COLUMN sort_order int NOT NULL DEFAULT 0,
    ADD COLUMN parent_id  uuid REFERENCES menus (menu_id);
CREATE INDEX menus_parent_id_idx ON menus (parent_id);

-- merchant_id kosong untuk aksi user platform. detail berisi nilai sebelum/sesudah tanpa data rahasia.
ALTER TABLE audit_logs
    ADD COLUMN merchant_id uuid REFERENCES merchants (merchant_id),
    ADD COLUMN target_type varchar(50),
    ADD COLUMN target_id   varchar(64),
    ADD COLUMN detail      jsonb;
CREATE INDEX audit_logs_merchant_created_idx ON audit_logs (merchant_id, created_at DESC);
CREATE INDEX audit_logs_action_created_idx ON audit_logs (action, created_at DESC);
CREATE INDEX audit_logs_target_idx ON audit_logs (target_type, target_id);

-- migrate:down
DROP INDEX audit_logs_target_idx;
DROP INDEX audit_logs_action_created_idx;
DROP INDEX audit_logs_merchant_created_idx;
ALTER TABLE audit_logs
    DROP COLUMN detail,
    DROP COLUMN target_id,
    DROP COLUMN target_type,
    DROP COLUMN merchant_id;

DROP INDEX menus_parent_id_idx;
ALTER TABLE menus
    DROP COLUMN parent_id,
    DROP COLUMN sort_order,
    DROP COLUMN icon,
    DROP COLUMN path;
