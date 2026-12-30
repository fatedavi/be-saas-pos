-- migrate:up
-- PSPDI-8: data awal agar database baru langsung bisa login dan menampilkan sidebar. Idempotent.

INSERT INTO roles (name) VALUES ('superadmin'), ('owner'), ('cashier') ON CONFLICT (name) DO NOTHING;
INSERT INTO plans (name, price) VALUES ('free', 0) ON CONFLICT (name) DO NOTHING;

-- Menu induk dan menu tunggal (path NULL = grup tanpa halaman sendiri).
INSERT INTO menus (name, description, path, icon, sort_order) VALUES
    ('Dashboard',         'Ringkasan platform',                '/platform/dashboard',   'dashboard',      10),
    ('Merchant',          'Kelola merchant',                   '/platform/merchants',   'storefront',     20),
    ('Subscribe',         'Langganan dan paket merchant',      '/platform/subscribe',   'card_membership',30),
    ('Audit Log',         'Riwayat aksi penting',              '/platform/audit-logs',  'history',        40),
    ('Pengaturan',        'Pengaturan platform',               '/platform/settings',    'settings',       50),
    ('Pesanan',           'Daftar dan status pesanan',         '/orders',               'receipt_long',   10),
    ('Produk',            'Manajemen produk',                  '/products',             'restaurant_menu',20),
    ('Inventory',         'Bahan baku dan stok',               NULL,                    'inventory_2',    30),
    ('Tampilan',          'Tampilan halaman pesan',            NULL,                    'palette',        40),
    ('Loyalty',           'Program loyalitas pelanggan',       '/loyalty',              'loyalty',        50),
    ('Pengguna dan Role', 'Pengguna dan hak akses',            '/users',                'group',          60),
    ('Report',            'Laporan penjualan',                 '/reports',              'bar_chart',      70),
    ('POS Kasir',         'Kasir',                             '/pos',                  'point_of_sale',  10)
ON CONFLICT (name) DO NOTHING;

-- Submenu. Induk dicari lewat nama.
INSERT INTO menus (name, description, path, icon, sort_order, parent_id) VALUES
    ('Item',           'Bahan baku',               '/inventory/items',           'category',  10, (SELECT menu_id FROM menus WHERE name = 'Inventory')),
    ('Stock Movement', 'Pergerakan stok',          '/inventory/stock-movements', 'swap_vert', 20, (SELECT menu_id FROM menus WHERE name = 'Inventory')),
    ('Theme',          'Tema tampilan',            '/appearance/themes',         'style',     10, (SELECT menu_id FROM menus WHERE name = 'Tampilan')),
    ('Asset',          'Gambar dan berkas',        '/appearance/assets',         'image',     20, (SELECT menu_id FROM menus WHERE name = 'Tampilan'))
ON CONFLICT (name) DO NOTHING;

-- Menu per role.
INSERT INTO role_menus (role_id, menu_id)
SELECT r.role_id, m.menu_id FROM roles r JOIN menus m ON m.name IN
    ('Dashboard', 'Merchant', 'Subscribe', 'Audit Log', 'Pengaturan')
WHERE r.name = 'superadmin'
ON CONFLICT DO NOTHING;

INSERT INTO role_menus (role_id, menu_id)
SELECT r.role_id, m.menu_id FROM roles r JOIN menus m ON m.name IN
    ('Pesanan', 'Produk', 'Inventory', 'Item', 'Stock Movement', 'Tampilan', 'Theme', 'Asset',
     'Loyalty', 'Pengguna dan Role', 'Report')
WHERE r.name = 'owner'
ON CONFLICT DO NOTHING;

INSERT INTO role_menus (role_id, menu_id)
SELECT r.role_id, m.menu_id FROM roles r JOIN menus m ON m.name = 'POS Kasir'
WHERE r.name = 'cashier'
ON CONFLICT DO NOTHING;

-- Paket free memakai semua menu merchant (pembatasan per paket diatur di tiket Subscribe).
INSERT INTO plan_menus (plan_id, menu_id)
SELECT p.plan_id, m.menu_id FROM plans p JOIN menus m ON m.name IN
    ('Pesanan', 'Produk', 'Inventory', 'Item', 'Stock Movement', 'Tampilan', 'Theme', 'Asset',
     'Loyalty', 'Pengguna dan Role', 'Report', 'POS Kasir')
WHERE p.name = 'free'
ON CONFLICT DO NOTHING;

-- Tiga tema awal (file_path adalah kunci tema yang dibaca FE).
INSERT INTO templates (name, file_path, plan_id)
SELECT t.name, t.file_path, (SELECT plan_id FROM plans WHERE name = 'free')
FROM (VALUES ('Classic', 'themes/classic'), ('Minimal', 'themes/minimal'), ('Warm', 'themes/warm')) AS t (name, file_path)
WHERE NOT EXISTS (SELECT 1 FROM templates x WHERE x.file_path = t.file_path);

-- migrate:down
DELETE FROM templates WHERE file_path IN ('themes/classic', 'themes/minimal', 'themes/warm')
  AND NOT EXISTS (SELECT 1 FROM merchants WHERE template_id = templates.template_id);
DELETE FROM plan_menus WHERE menu_id IN (SELECT menu_id FROM menus WHERE path IS NOT NULL OR name IN ('Inventory', 'Tampilan'));
DELETE FROM role_menus WHERE menu_id IN (SELECT menu_id FROM menus WHERE path IS NOT NULL OR name IN ('Inventory', 'Tampilan'));
DELETE FROM menus WHERE parent_id IS NOT NULL;
DELETE FROM menus WHERE name IN ('Dashboard', 'Merchant', 'Subscribe', 'Audit Log', 'Pengaturan', 'Pesanan', 'Produk',
    'Inventory', 'Tampilan', 'Loyalty', 'Pengguna dan Role', 'Report', 'POS Kasir');
