# Changelog

Format mengikuti [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
versi mengikuti [Semantic Versioning](https://semver.org/).

## [0.8.0] - 2026-12-30

### Added (PSPDI-22)
- Pencatatan audit log: login, login gagal, penguncian akun, logout, ganti password, refresh token terpakai ulang,
  buat/ubah/nonaktifkan/aktifkan merchant (ubah memuat nilai sebelum dan sesudah tiap field). `detail` disaring dari
  kunci rahasia (password, token, hash, kartu); gagal menulis log tidak menggagalkan request
- `GET /api/v1/platform/audit-logs` (superadmin, semua merchant) dan `GET /api/v1/audit-logs` (owner, merchant dari token),
  dengan filter user, aksi, objek, rentang tanggal, dan paginasi. Hanya baca: tidak ada rute ubah/hapus

### Added (PSPDI-7, PSPDI-8)
- Migrasi 009: `menus` mendapat `path`, `icon`, `sort_order`, `parent_id`; `audit_logs` mendapat `merchant_id`,
  `target_type`, `target_id`, `detail` (jsonb) beserta indeks
- Migrasi 010 (idempotent): role, 17 menu sidebar (platform, merchant, kasir; Inventory dan Tampilan bersubmenu),
  `role_menus`, `plan_menus` paket free, dan 3 tema awal. Database baru langsung bisa login dan melihat sidebar
- Menu di response login berisi `path`, `icon`, `sortOrder`, `parentId` dan berurutan sebagai pohon

### Added (PSPDI-10)
- Otorisasi per rute: `requireRoles` (daftar role) dan `requireTenant` (owner/cashier dengan `merchantId` di token)
- Isolasi data merchant: `merchant_id` hanya dari klaim token (`util.WithTenant`), tidak pernah dari body/query/path;
  repository menolak query tenant tanpa context tenant (fail closed); merchant yang ditangguhkan atau dinonaktifkan
  ditolak di setiap request walau access token belum kedaluwarsa
- `GET /api/v1/merchant/info`: identitas merchant milik user yang login (endpoint tenant pertama, dasar uji isolasi)

### Added
- Kolom audit otomatis (PSPDI-3): user pelaku dibawa lewat context (`util.WithActor`, diisi middleware auth) dan
  repository mengisi `created_by`/`updated_by` lewat helper baku; test `TestWritesUseAuditHelpers` menggagalkan build
  bila ada INSERT/UPDATE tabel ber-audit yang menulis kolom itu sendiri
- Soft delete (PSPDI-4): query list bawaan hanya baris `is_active = 'Y'`; `GET /platform/merchants?includeInactive=true`
  menyertakan yang nonaktif untuk superadmin

### Changed
- `GET /platform/merchants` tidak lagi menampilkan merchant nonaktif secara bawaan
- `UpdateMerchant` dan `NewMerchant` tidak lagi membawa ID pelaku eksplisit

## [0.7.0] - 2026-12-27

### Added
- `POST /api/v1/auth/change-password`: ganti password user yang login; password lama salah dihitung sebagai percobaan gagal,
  semua sesi lama dicabut, dan response berisi sesi baru
- Wajib ganti password sementara dipaksa di BE: claim JWT `mcp`; endpoint selain change-password dan logout menjawab `403 AUTH-006`
- Master data status merchant (tabel `merchant_statuses`) dengan flag `allow_login`, `show_public`, `selectable_on_create`;
  endpoint `GET /api/v1/platform/merchant-statuses`; response merchant memuat `statusName`
- Aturan validasi dibaca dari `system_configs` (slug, kebijakan password, batas login gagal), di-cache 1 menit
- Migrasi 008
- `docs/api-endpoints.md` (draf daftar endpoint) dan koleksi Postman diperbarui

### Changed
- Validasi dipindah dari constraint database ke BE: CHECK dari migrasi 007 dihapus oleh migrasi 008
- `AUTH_MAX_FAILED_ATTEMPTS` dan `AUTH_LOCK_DURATION` tidak lagi dipakai; nilainya ada di `system_configs`
- Pengecekan status `SUSPENDED` yang ditulis langsung di kode diganti flag `allow_login` dari master data
- Password superadmin dari env mengikuti kebijakan password (minimum tetap 12 karakter)

## [0.6.0] - 2026-12-26

### Added
- PSPDI-20: CRUD merchant untuk superadmin: `POST/GET /api/v1/platform/merchants`,
  `GET/PUT/DELETE /api/v1/platform/merchants/{merchantId}` (DELETE = nonaktifkan, soft delete)
- Membuat merchant sekaligus akun owner pertama dalam satu transaksi; password sementara tampil sekali (`mustChangePassword`)
- Validasi slug: huruf kecil, angka, tanda hubung, tanpa spasi, 3-50 karakter, unik (duplikat `409 PLT-001`), tidak bisa diubah setelah dibuat
- Menonaktifkan merchant mencabut semua refresh token user-nya dan memblokir login (`AUTH-003`)
- Superadmin pertama dibuat dari `SUPERADMIN_EMAIL`/`SUPERADMIN_PASSWORD` saat app start bila belum ada
- Migrasi 007: CHECK format `slug`, format `queue_prefix`, dan konsistensi cabang/merchant pusat
- Koleksi Postman `docs/postman/KASORA.postman_collection.json` dengan contoh request dan response; aturan memperbaruinya ada di `CLAUDE.md`

## [0.5.0] - 2026-12-24

### Added
- PSPDI-9: `POST /api/v1/auth/login`, `POST /api/v1/auth/refresh`, `POST /api/v1/auth/logout`
- Password di-hash dengan argon2id; access token JWT HS256 berumur 15 menit dengan claim minimal
  (`sub`, `mid`, `role`, `jti`, `iat`, `exp`); refresh token acak di cookie `httpOnly`, disimpan sebagai hash SHA-256 dan dirotasi tiap dipakai
- Akun dikunci 15 menit setelah 5 kali login gagal (`AUTH-005`, header `Retry-After`)
- Pemakaian ulang refresh token yang sudah dirotasi mencabut semua sesi user
- Migrasi 006: `users.failed_login_attempts`, `users.locked_until`, `users.must_change_password`, tabel `sessions`
- Env baru: `JWT_SECRET` (wajib) dan `AUTH_*` (lihat README)

### Changed
- Semua response memakai envelope `{status, code, message, data}` dengan kode berformat `<MODUL>-<NNN>`
  (mis. `AUTH-000` sukses, `AUTH-001` kredensial salah, `GEN-006` validasi gagal)
- Body request dibatasi 1 MiB dan hanya menerima satu objek JSON
- `InitHTTPDependency` dan `usecase.NewUsecase` kini mengembalikan error (config auth tidak valid menghentikan start)

## [0.4.0] - 2026-12-22

### Added
- Endpoint `GET /health` (`/healthz` tetap ada untuk healthcheck Docker)
- GitHub Actions CI: build, vet, test, golangci-lint, gosec
- Unit test untuk endpoint health

## [0.3.0] - 2026-12-17

### Changed
- Customer digabung ke tabel `users` dengan flag `is_customer`; tabel `customers` dihapus
- Satu customer satu baris untuk semua merchant; `loyalty_members` per `user_id` + `merchant_id`
- `orders.user_id` berelasi ke `users.user_id` (customer yang membeli)

## [0.2.0] - 2026-12-16

### Added
- Migrasi semua tabel berdasarkan ERD hasil revisi
- Seed data dasar: role `superadmin`, `owner`, `cashier` dan plan `free`

### Perubahan terhadap ERD awal
- `orders` dipecah menjadi `orders` + `order_items`
- `order_id` memakai uuid; nomor antrian di `queue_no` (unik per merchant per tanggal), prefix opsional di `merchants.queue_prefix`
- `products.recipe` (json) diganti tabel `product_items`
- Stok dipindah ke `item_stocks` (satu item bisa di banyak gudang), quantity memakai `numeric(12,3)`
- `menu_ids` diganti tabel `role_menus` dan `plan_menus`; `menus.user_id` dihapus
- Tabel baru `customers`; `loyalty_members` berelasi ke `customers`
- `categories` tetap global, nama unik
- ID uuid memakai tipe native PostgreSQL; `discount` dalam persen

## [0.1.0] - 2026-12-16

Fase 1: inisialisasi project.

### Added
- Project awal Go 1.25 (REST `net/http`, Clean Architecture), endpoint `GET /healthz`
- Docker Compose untuk lokal: app, PostgreSQL 15, dbmate
- Migrasi baseline (belum ada tabel domain)
- README dan CHANGELOG
