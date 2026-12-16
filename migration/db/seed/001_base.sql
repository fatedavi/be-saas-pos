-- Data dasar. Aman dijalankan berulang.
INSERT INTO roles (name) VALUES ('superadmin'), ('owner'), ('cashier')
ON CONFLICT (name) DO NOTHING;

INSERT INTO plans (name, price) VALUES ('free', 0)
ON CONFLICT (name) DO NOTHING;
