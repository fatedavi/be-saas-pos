# Changelog

Format mengikuti [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
versi mengikuti [Semantic Versioning](https://semver.org/).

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
