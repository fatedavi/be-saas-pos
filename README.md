# KASORA

Backend SaaS POS (Point of Sale) multi-merchant.

- **Bahasa**: Go 1.25 (`net/http`, tanpa framework), Clean Architecture
- **Database**: PostgreSQL 15
- **Migrasi**: dbmate 2.28
- **Local environment**: Docker Compose, opsional devbox

## Status

Fase 1: inisialisasi project, database lokal, dan migrasi semua tabel.
Endpoint yang sudah ada: `/health`, `/api/v1/auth/{login,refresh,change-password,logout}`, serta CRUD merchant dan master status untuk superadmin (`/api/v1/platform/merchants`, `/api/v1/platform/merchant-statuses`).
Koleksi Postman (request + contoh response): `docs/postman/KASORA.postman_collection.json`, tinggal di-import.
Daftar endpoint yang direncanakan ada di `docs/api-endpoints.md` (draf).
Riwayat perubahan ada di [CHANGELOG.md](CHANGELOG.md).

## Quick start

Cukup butuh Docker + Docker Compose.

```bash
git clone https://github.com/fatedavi/be-saas-pos.git
cd be-saas-pos
cp .env.example .env
# isi JWT_SECRET (wajib, min. 32 karakter), mis. otomatis:
sed -i "s|^JWT_SECRET=.*|JWT_SECRET=$(openssl rand -base64 48)|" .env

docker compose up -d --build     # db + migrations + app
curl localhost:8000/health       # -> ok
```

| Service | Container | Alamat di host |
|---|---|---|
| API | `kasora-app` | `localhost:8000` |
| PostgreSQL | `kasora-db` | `127.0.0.1:5433` |
| Migrasi (jalan sekali lalu exit) | `kasora-migrations` | - |

Kredensial DB lokal: user `postgres`, password `postgres`, database `kasora_db`. Hanya untuk development.

## Menjalankan app di host

Untuk development tanpa rebuild image. Butuh [devbox](https://www.jetify.com/devbox) atau Go 1.25.

```bash
devbox shell                     # Go, dbmate, golangci-lint, gosec, delve + git hooks
docker compose up -d db
make migrate-up
make dev-run
```

## Database

```bash
docker compose up -d db                              # start Postgres
docker compose run --rm migrations                   # jalankan migrasi
docker compose run --rm migrations status            # status migrasi
docker compose run --rm migrations rollback          # rollback 1 migrasi
docker compose exec db psql -U postgres -d kasora_db # masuk psql
docker compose exec -T db psql -U postgres -d kasora_db < migration/db/seed/001_base.sql  # seed data dasar
docker compose down                                  # stop, data tetap ada
docker compose down -v                               # stop + HAPUS semua data
```

Buat migrasi baru (di dalam devbox): `make migration-new name=create_xxx_table`.
File migrasi ada di `migration/db/script/`, seed di `migration/db/seed/`.

## Perintah development

```bash
make dev-run            # run di host
make test               # unit test
make lint               # golangci-lint + gosec
make generate-mock      # regenerate gomock
docker compose up -d --build app                 # rebuild app
docker compose --profile debug up -d app-debug   # delve di :4000 (stop service app dulu)
```

## Konfigurasi

Dibaca dari environment atau `.env` (contoh: `.env.example`).

| Env | Default lokal | Keterangan |
|---|---|---|
| `HTTP_PORT` | `8000` | Port HTTP |
| `LOG_LEVEL` | `-1` | slog: -4 debug, 0 info, 4 warn, 8 error |
| `LOG_DIRECTORY` | kosong | Direktori file log |
| `DB_DRIVER` | `postgres` | Driver database |
| `DB_HOST` | `localhost` | `db` jika app jalan di compose |
| `DB_PORT` | `5433` | `5432` jika app jalan di compose |
| `DB_USERNAME` | `postgres` | User database |
| `DB_PASSWORD` | `postgres` | Password database |
| `DB_NAME` | `kasora_db` | Nama database |
| `DB_SSL_MODE` | `disable` | SSL mode |
| `JWT_SECRET` | kosong | **Wajib**, min. 32 karakter. App gagal start bila kosong atau pendek |
| `AUTH_ACCESS_TOKEN_TTL` | `15m` | Umur access token |
| `AUTH_REFRESH_TOKEN_TTL` | `168h` | Umur refresh token (cookie `httpOnly`) |
| `AUTH_COOKIE_SECURE` | `true` | Atribut `Secure` cookie refresh; `false` hanya untuk dev lewat HTTP |
| `SUPERADMIN_EMAIL` / `SUPERADMIN_PASSWORD` | kosong | Membuat superadmin pertama saat start bila belum ada (password min. 12 karakter). Hapus password dari env setelahnya |
| `SUPERADMIN_NAME` | `Super Admin` | Nama superadmin pertama |

## Aturan validasi dan master data

Nilai aturan dibaca BE dari tabel `system_configs` (baris aktif) dan di-cache 1 menit, jadi bisa diubah tanpa deploy:

| `config_key` | Bawaan | Fungsi |
|---|---|---|
| `merchant.slug.pattern` | `^[a-z0-9]+(-[a-z0-9]+)*$` | Pola slug merchant (selalu dibatasi `a-z`, `0-9`, `-`) |
| `merchant.slug.min_length` / `max_length` | `3` / `50` | Panjang slug |
| `merchant.slug.reserved` | `api,admin,public,...` | Slug terlarang (dipisah koma) |
| `password.min_length` / `max_length` | `10` / `128` | Kebijakan password baru (minimum mutlak 8) |
| `auth.max_failed_attempts` | `5` | Login gagal sebelum akun dikunci |
| `auth.lock_duration_minutes` | `15` | Lama akun dikunci |

Nilai tidak valid diganti nilai bawaan (dengan peringatan di log). Status merchant ada di tabel `merchant_statuses`
dengan flag `allow_login`, `show_public`, dan `selectable_on_create` yang menentukan perilaku BE.

## Postman

Import `docs/postman/KASORA.postman_collection.json` ke Postman. Variabel koleksi: `baseUrl` (default `http://localhost:8000`),
`accessToken` (diisi otomatis oleh **Auth > Login**), dan `merchantId` (diisi otomatis oleh **Create merchant**).
Untuk dev lewat HTTP biasa set `AUTH_COOKIE_SECURE=false` agar cookie refresh dikirim.
Setiap endpoint baru wajib ditambahkan ke koleksi ini (lihat `CLAUDE.md`).

## Struktur

```
.
├── main.go                     # bootstrap: config → logger → modules → server → graceful shutdown
├── init/
│   ├── config/                 # env → config struct
│   ├── logger/                 # slog JSON logger
│   ├── modules/                # infra modules (db, ...)
│   └── server/                 # HTTP server, middleware, /health
├── internal/
│   ├── entity/                 # struct domain, tanpa logic
│   ├── handler/http/           # routes, JSON ↔ entity, validasi, error → HTTP status
│   ├── usecase/                # business logic; interface repo di common.go
│   ├── repository/db/          # database/sql, tanpa ORM
│   ├── repository/adapter/     # client API eksternal
│   ├── dependency/             # wiring DI manual
│   └── _mock/                  # output gomock
├── migration/db/{script,seed}  # migrasi dbmate + seed SQL
├── util/                       # env, sentinel error, graceful shutdown
├── deployment/                 # Dockerfile (app + debug)
└── scripts/                    # init-module, git hooks
```

Arah dependency satu arah: **Handler → Usecase → Repository**.

## Menambah endpoint baru

1. Handler: `internal/handler/http/<action>.go` (pakai `decodeJSON`, `writeJSON`, `writeError` dari `common.go`)
2. Daftarkan route di `RegisterRoutes` (`internal/handler/http/init.go`)
3. Tambah method ke interface `Usecase` di `internal/handler/http/common.go`
4. Usecase: `internal/usecase/<action>.go` + interface repository di `internal/usecase/common.go`
5. Repository: `internal/repository/db/` atau `internal/repository/adapter/`
6. Wiring di `internal/dependency/http.go`
7. `make generate-mock`, lalu tulis test dengan gomock + `httptest`

## Konvensi commit

[Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`, `chore:`, `docs:`, `refactor:`, `test:`.
Setiap perubahan yang berdampak dicatat di `CHANGELOG.md`.
