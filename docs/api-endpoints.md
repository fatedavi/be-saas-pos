# KASORA: Daftar Endpoint, Request, dan Response

**Status:** Draft untuk didiskusikan, belum final
**Sumber:** 16 layar utama dari export Stitch (teks tombol, field, data contoh), dicocokkan dengan ERD sekarang (migrasi 000–005)
**Prefix:** `/api/v1`

Dokumen ini berisi **usulan** kontrak. Hal yang bergantung pada keputusan terbuka (bagian 15) ditandai ⚠️ dan memakai nilai default yang disarankan.

| Tanda | Arti |
|---|---|
| ✅ | ERD sudah mendukung |
| ⚠️ | Butuh perubahan ERD (bagian 14) |
| 🕓 | Ditunda ke fase berikutnya |
| ❌ | Di luar ERD |

---

## 1. Konvensi

### 1.1 Umum
- JSON `camelCase`. Kolom database tetap `snake_case`.
- ID: UUID string, kecuali `categoryId`, `templateId`, `planId`, `roleId` (integer).
- **Uang dan quantity desimal dikirim sebagai string** (`"28000.00"`, `"0.250"`). Angka biasa hanya untuk hitungan bulat (jumlah, persen, halaman).
- Timestamp: ISO 8601 UTC (`2026-12-23T07:15:00Z`). Tanggal bisnis (`queueDate`): `YYYY-MM-DD` menurut zona waktu merchant.
- `isActive` di API berupa boolean (di database `Y`/`N`).
- `merchantId` **selalu diambil dari token**, tidak pernah dari body atau query (kecuali `/platform/*`).
- ID milik merchant lain dijawab **404**, bukan 403.

### 1.2 Autentikasi
- Header: `Authorization: Bearer <accessToken>` (umur 15 menit). ⚠️
- Refresh token dikirim sebagai cookie `refresh_token` (`HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth`) dan dirotasi setiap dipakai. ⚠️
- **Isi JWT (claims) dibuat minimal**, karena payload JWT hanya ditandatangani, tidak dienkripsi, sehingga bisa dibaca siapa pun yang memegang token: `sub` (userId), `mid` (merchantId), `role`, `jti`, `iat`, `exp`. Data profil, menu, dan outlet **tidak** dimasukkan ke JWT, melainkan dikirim di body response login dan refresh.
- Tidak ada `GET /auth/me`. FE menyimpan `user`, `merchant`, `menus`, `outlets` dari response login di memori (bukan `localStorage`). Setelah halaman dimuat ulang, FE memanggil `POST /auth/refresh` yang mengembalikan data yang sama.
- Endpoint `/public/*` tidak memakai token login (lihat bagian 11).

### 1.3 Envelope response
Template (disepakati):
```json
{
  "status": "success",
  "code": "ORD-000",
  "message": "success get something!",
  "data": {}
}
```
- `status`: `"success"` atau `"error"`.
- `code`: string berformat `<MODUL>-<NNN>` (lihat 1.4). `<MODUL>-000` berarti sukses di modul itu.
- `message`: teks untuk manusia. Boleh berubah antar versi, jadi **FE tidak boleh bercabang berdasarkan `message`**, hanya berdasarkan `code`.
- `data`: isi response (generic), `null` bila tidak ada isi.

Contoh error:
```json
{
  "status": "error",
  "code": "GEN-006",
  "message": "Validation failed",
  "data": { "errors": [{ "field": "price", "message": "must be >= 0" }] }
}
```
`data` pada error selain validasi adalah `null`. Pesan error tidak boleh membocorkan detail internal (SQL, stack trace, nama tabel).

### 1.4 Katalog `code`

Format: `<MODUL>-<NNN>`, tiga digit. `000` = sukses, `001` dan seterusnya = error khas modul. Kode yang sudah dipakai **tidak boleh diubah artinya** dan nomornya tidak dipakai ulang.

Prefix modul: `GEN` (umum), `AUTH`, `DSH` (dashboard dan laporan), `ORD`, `PRD`, `CAT`, `INV`, `APR` (tampilan), `MRC` (profil dan pengaturan toko), `AST`, `TBL`, `USR` (pengguna, role, menu), `LYL`, `SUB`, `AUD`, `PUB` (halaman publik), `PLT` (platform).

**Error umum** (berlaku untuk semua endpoint):

| HTTP | `code` | Kapan |
|---|---|---|
| 400 | `GEN-001` | JSON rusak atau parameter tidak bisa dibaca |
| 401 | `GEN-002` | Token tidak ada, rusak, atau kedaluwarsa |
| 403 | `GEN-003` | Role atau plan tidak punya akses |
| 404 | `GEN-004` | Data tidak ada **atau milik merchant lain** |
| 409 | `GEN-005` | Bentrok data tanpa kode khusus (mis. nomor meja ganda) |
| 422 | `GEN-006` | Field tidak lolos validasi |
| 429 | `GEN-007` | Terlalu banyak request (header `Retry-After`) |
| 500 | `GEN-008` | Kesalahan server (juga dipakai untuk 501 dan 504) |

**Error khas modul:**

| HTTP | `code` | Arti |
|---|---|---|
| 401 | `AUTH-001` | Email atau password salah (pesan sama untuk keduanya) |
| 401 | `AUTH-002` | Refresh token tidak valid, kedaluwarsa, atau dipakai ulang |
| 403 | `AUTH-003` | Merchant ditangguhkan |
| 403 | `AUTH-004` | Outlet tidak boleh diakses user ini |
| 429 | `AUTH-005` | Akun dikunci sementara setelah N kali login gagal (aturan `auth.max_failed_attempts`; header `Retry-After`, detik) |
| 403 | `AUTH-006` | User masih memakai password sementara: hanya Change password dan Logout yang boleh dipanggil |
| 409 | `ORD-001` | Perpindahan status order tidak diizinkan |
| 409 | `ORD-002` | Order sudah tidak bisa diubah |
| 409 | `ORD-003` | Order sudah dibayar |
| 409 | `ORD-004` | Order sudah dibatalkan |
| 422 | `ORD-005` | Produk tidak tersedia atau tidak aktif |
| 409 | `ORD-006` | `Idempotency-Key` sama tapi isi request berbeda |
| 409 | `ORD-007` | Merchant sedang tidak menerima pesanan |
| 409 | `PRD-001` | SKU sudah dipakai |
| 409 | `CAT-001` | Kategori masih dipakai produk |
| 409 | `INV-001` | Bahan masih dipakai resep produk aktif |
| 422 | `INV-002` | Stok akan menjadi negatif |
| 403 | `APR-001` | Template tidak termasuk plan merchant |
| 409 | `AST-001` | Asset masih dipakai |
| 413 | `AST-002` | File terlalu besar |
| 415 | `AST-003` | Tipe file tidak didukung |
| 404 | `TBL-001` | Meja tidak ditemukan atau token meja tidak valid |
| 403 | `TBL-002` | Batas jumlah meja pada plan tercapai |
| 409 | `USR-001` | Email sudah terdaftar |
| 409 | `PLT-001` | Slug sudah dipakai |

**Kode sukses** dipakai sesuai modul endpoint: `AUTH-000`, `DSH-000`, `ORD-000`, `PRD-000`, `CAT-000`, `INV-000`, `APR-000`, `MRC-000`, `AST-000`, `TBL-000`, `USR-000`, `LYL-000`, `SUB-000`, `AUD-000`, `PUB-000`, `PLT-000`. Pada contoh response di bawah, hanya `data` yang ditulis.

Di tiap endpoint di bawah hanya ditulis error yang **khas** untuk endpoint itu. Error umum tidak diulang.

### 1.5 Paginasi
Query: `page` (default 1), `perPage` (default 20, **maksimum 100**), `search`.
```json
{
  "status": "success", "code": "PRD-000", "message": "Success",
  "data": {
    "items": [],
    "pagination": { "page": 1, "perPage": 20, "total": 0, "lastPage": 0 }
  }
}
```
Pada contoh di bawah, `data` untuk daftar ditulis `Paged<X>` yang berarti bentuk di atas dengan `items` berisi `X`.

### 1.6 Akses
`superadmin` (platform), `owner`, `cashier` (nama role di seed). "Merchant" berarti `owner` atau `cashier`. Menu yang tampil di sidebar ditentukan `role_menus` ∩ `plan_menus`, tetapi **setiap endpoint tetap memeriksa akses di server**.

---

## 2. Skema bersama

Skema ini dirujuk di endpoint dengan namanya.

### User
```json
{
  "userId": "0b4b4d0e-6f1c-4d5e-9a3b-1f2e3d4c5b6a",
  "name": "Ahmad Fauzi",
  "email": "ahmad@kopiruangtenang.id",
  "phone": "081234567890",
  "role": { "roleId": 2, "name": "owner" },
  "merchantId": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
  "isActive": true
}
```

### Category
```json
{ "categoryId": 1, "name": "Kopi Signature" }
```

### Product
```json
{
  "productId": "b1e7c3a2-0000-4000-8000-000000000001",
  "sku": "SKU-KOP-001",
  "name": "Kopi Susu Senopati Gula Aren",
  "description": "Espresso double shot, susu segar, gula aren organik.",
  "categoryId": 1,
  "categoryName": "Kopi Signature",
  "price": "28000.00",
  "hpp": "9500.00",
  "marginPercent": "66.07",
  "badge": "BESTSELLER",
  "channels": ["POS", "QR"],
  "isAvailable": true,
  "isActive": true,
  "assetId": "a0000000-0000-4000-8000-000000000001",
  "imageUrl": "https://cdn.example.com/a/kopi-susu.webp",
  "options": [
    { "name": "Sugar Level", "values": ["Normal", "Less Sugar", "No Sugar"] },
    { "name": "Ice Level", "values": ["Normal Ice", "Less Ice", "No Ice"] }
  ],
  "recipeCount": 3,
  "createdAt": "2026-12-20T03:00:00Z",
  "updatedAt": "2026-12-22T09:30:00Z"
}
```
`hpp` dan `marginPercent` dihitung server dari resep (`product_items` × harga `items`). `badge`: `BESTSELLER`, `NEW`, `HEALTHY`, `RECOMMENDED`, atau `null`. ⚠️ `sku`, `badge`, `channels`, `isAvailable`, `options`.

### Item (bahan baku)
```json
{
  "itemId": "c2000000-0000-4000-8000-000000000001",
  "name": "Susu Segar",
  "unit": "liter",
  "minStock": "5.000",
  "totalStock": "25.250",
  "price": "18000.00",
  "stockStatus": "OK",
  "isActive": true
}
```
`price` = HPP per unit. `stockStatus`: `OK`, `LOW` (≤ `minStock`), `OUT` (= 0). `totalStock` = jumlah semua gudang.

### StockMovement
```json
{
  "stockMovementId": "d3000000-0000-4000-8000-000000000001",
  "itemId": "c2000000-0000-4000-8000-000000000001",
  "itemName": "Susu Segar",
  "warehouseId": "e4000000-0000-4000-8000-000000000001",
  "warehouseName": "Gudang Depan",
  "productId": null,
  "quantity": "10.000",
  "unit": "liter",
  "action": "IN",
  "itemPrice": "18000.00",
  "note": "Restock mingguan",
  "createdAt": "2026-12-23T02:00:00Z",
  "createdBy": { "userId": "0b4b4d0e-6f1c-4d5e-9a3b-1f2e3d4c5b6a", "name": "Ahmad Fauzi" }
}
```
`action`: `IN`, `OUT`, `ADJUST`. Untuk `IN` dan `OUT`, `quantity` selalu positif. Untuk `ADJUST`, `quantity` adalah selisih bertanda (`"-2.000"`).

### Warehouse
```json
{ "warehouseId": "e4000000-0000-4000-8000-000000000001", "name": "Gudang Depan", "address": "Jl. Senopati No. 1", "isActive": true }
```

### Table
```json
{ "tableId": "f5000000-0000-4000-8000-000000000001", "tableNo": "07", "qrUrl": "https://menu.kasora.id/t/9f8e7d6c5b4a3210", "isActive": true }
```
⚠️ tabel `tables`.

### OrderItem
```json
{
  "orderItemId": "11000000-0000-4000-8000-000000000001",
  "productId": "b1e7c3a2-0000-4000-8000-000000000001",
  "name": "Kopi Susu Senopati Gula Aren",
  "quantity": "2.000",
  "unitPrice": "28000.00",
  "discount": 0,
  "options": { "Sugar Level": "Less Sugar", "Ice Level": "Less Ice" },
  "note": "Es dipisah",
  "totalAmount": "56000.00"
}
```
`name` dan `unitPrice` adalah **snapshot saat transaksi**, tidak ikut berubah kalau produk diedit.

### Order
```json
{
  "orderId": "22000000-0000-4000-8000-000000000001",
  "queueCode": "KT-078",
  "queueNo": 78,
  "queueDate": "2026-12-23",
  "channel": "QR",
  "status": "NEW",
  "tableNo": "07",
  "customerName": "Kak Dimas",
  "userId": null,
  "note": "Antar berbarengan ya mas",
  "items": [],
  "subtotal": "48000.00",
  "discount": 0,
  "taxAmount": "4800.00",
  "totalAmount": "52800.00",
  "paymentMethod": null,
  "paidAt": null,
  "timeline": [{ "status": "NEW", "at": "2026-12-23T03:42:00Z" }],
  "createdAt": "2026-12-23T03:42:00Z"
}
```
- `status`: `NEW` (Baru), `PROCESSING` (Diproses), `READY` (Siap Disajikan), `DONE` (Selesai), `CANCELLED` (Batal).
- `channel`: `POS` atau `QR`. `userId` hanya terisi kalau pemesan adalah member loyalty.
- `paymentMethod`: `CASH`, `QRIS`, `EDC`, atau `null`.
- Perhitungan: `totalAmount = subtotal × (1 − discount/100) + taxAmount`, dengan pajak dihitung dari subtotal setelah diskon.
- ⚠️ `channel`, `customerName`, `taxAmount`, `paymentMethod`, `paidAt`, `timeline`.

**State machine status:** `NEW → PROCESSING → READY → DONE`; `NEW` atau `PROCESSING → CANCELLED`. `DONE` dan `CANCELLED` bersifat final.

### MerchantProfile
```json
{
  "name": "Kopi Ruang Tenang",
  "slug": "krt-senopati",
  "tagline": "Tempat singgah & racikan kopi spesialti di sudut kota.",
  "address": "Jl. Senopati No. 1, Jakarta Selatan",
  "logoAssetId": "a0000000-0000-4000-8000-000000000010",
  "logoUrl": "https://cdn.example.com/a/logo.png",
  "coverAssetId": null,
  "coverUrl": null,
  "openingHours": [{ "day": "MON", "open": "08:00", "close": "22:00" }],
  "links": { "instagram": "@kopiruangtenang", "whatsapp": "6281234567890", "googleReview": "https://g.page/r/xxxx" },
  "wifi": { "ssid": "RuangTenang-Guest", "password": "kopienak123" },
  "taxPercent": 10,
  "timezone": "Asia/Jakarta",
  "acceptingOrders": true,
  "autoAccept": false
}
```
⚠️ seluruhnya (tabel pengaturan per merchant). `slug` hanya terbaca, tidak bisa diubah merchant.

### Appearance
```json
{ "templateId": 1, "themeKey": "warm-amber", "showCover": true, "showBadge": true }
```
`templateId` = layout (A foto besar, B kartu grid, C minimalis). `themeKey` = salah satu dari 10 warna. ⚠️ keputusan #6.

### Asset
```json
{ "assetId": "a0000000-0000-4000-8000-000000000001", "url": "https://cdn.example.com/a/kopi-susu.webp", "imageUrl": "https://cdn.example.com/a/kopi-susu-thumb.webp", "content": "image/webp", "createdAt": "2026-12-20T03:00:00Z" }
```

### LoyaltyMember
```json
{ "loyaltyMemberId": "33000000-0000-4000-8000-000000000001", "userId": "44000000-0000-4000-8000-000000000001", "name": "Budi", "phone": "081298765432", "goalCount": 10, "currentCount": 7, "description": "Beli 10 gratis 1" }
```

### AuditLog
```json
{ "auditLogId": "55000000-0000-4000-8000-000000000001", "userId": "0b4b4d0e-6f1c-4d5e-9a3b-1f2e3d4c5b6a", "userName": "Ahmad Fauzi", "merchantId": "9f3c2d10-...", "action": "MERCHANT_UPDATED", "targetType": "MERCHANT", "targetId": "9f3c2d10-...", "detail": { "changes": { "name": { "from": "A", "to": "B" } } }, "ipAddress": "103.10.20.30", "createdAt": "2026-12-23T03:00:00Z" }
```
`merchantId`, `targetType`, `targetId`, `detail`, `ipAddress` bisa `null`.

### PlatformMerchant
```json
{
  "merchantId": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
  "name": "Kopi Ruang Tenang Senopati",
  "slug": "krt-senopati",
  "planId": 2,
  "planName": "Growth",
  "status": "ACTIVE",
  "currentPeriodStart": "2026-01-01T00:00:00Z",
  "currentPeriodEnd": "2026-12-31T23:59:59Z",
  "templateId": 1,
  "themeKey": "warm-amber",
  "isBranch": false,
  "masterMerchantId": null,
  "isActive": true,
  "ownerEmail": "ahmad@kopiruangtenang.id"
}
```
`status` berasal dari master data `merchant_statuses` (✅): `TRIAL` (Percobaan), `ACTIVE` (Aktif), `GRACE` (Grace Period), `SUSPENDED` (Ditangguhkan); `statusName` ikut dikirim. Perilaku tiap status dibaca BE dari flag `allow_login`, `show_public`, `selectable_on_create`, bukan dari teks status. PSPDI-34 menyebut `PAST_DUE`: bila istilahnya dipakai, cukup ubah baris master. `billingCycle` (Bulanan/Tahunan) ada di layar tapi belum ada di ERD ⚠️ 🕓.

---

## 3. Auth (layar Login)

Layar Login hanya punya email, password, dan tombol Masuk. **Tidak ada layar register, lupa password, maupun reset password.** Merchant dibuat superadmin; reset password dilakukan admin (bagian 10).

### `POST /auth/login`
Akses: publik. Rate limit ketat per IP dan per email.

Request:
```json
{ "email": "ahmad@kopiruangtenang.id", "password": "••••••••••••" }
```
Response `200` (+ cookie `refresh_token`), dengan envelope lengkap:
```json
{
  "status": "success",
  "code": "AUTH-000",
  "message": "Login berhasil",
  "data": {
    "accessToken": "eyJhbGciOi...",
    "tokenType": "Bearer",
    "expiresIn": 900,
    "user": { "userId": "0b4b4d0e-...", "name": "Ahmad Fauzi", "email": "ahmad@kopiruangtenang.id", "phone": "081234567890", "role": { "roleId": 2, "name": "owner" } },
    "merchant": { "merchantId": "7c9e6679-...", "name": "Kopi Ruang Tenang - Senopati", "slug": "krt-senopati", "status": "ACTIVE", "planId": 2, "isBranch": false },
    "menus": [
      { "menuId": "66000000-...", "name": "Pesanan", "description": "Daftar dan status pesanan", "path": "/orders", "icon": "receipt_long", "sortOrder": 10, "parentId": null },
      { "menuId": "66000000-...", "name": "Inventory", "description": "Bahan baku dan stok", "path": null, "icon": "inventory_2", "sortOrder": 30, "parentId": null },
      { "menuId": "66000000-...", "name": "Item", "description": "Bahan baku", "path": "/inventory/items", "icon": "category", "sortOrder": 10, "parentId": "66000000-..." }
    ],
    "outlets": [
      { "merchantId": "7c9e6679-...", "name": "Kopi Ruang Tenang - Senopati", "isCurrent": true },
      { "merchantId": "8d0f7780-...", "name": "Kopi Ruang Tenang - Dharmawangsa", "isCurrent": false }
    ],
    "mustChangePassword": false
  }
}
```
`menus` = `role_menus` ∩ `plan_menus`, berurutan sebagai pohon (induk lalu anak-anaknya menurut `sortOrder`); `path` kosong untuk grup tanpa halaman, `parentId` kosong untuk menu tingkat atas. Data awal menu, role, dan 3 tema ada di migrasi 010. `outlets` berisi outlet yang boleh diakses user (keputusan #5). Bentuk `data` ini disebut **`AuthSession`** dan dipakai juga oleh `refresh` dan `switch-outlet`.

Error: `401 AUTH-001` (pesan sama untuk email salah atau password salah; customer `is_customer='Y'` juga ditolak dengan pesan yang sama), `403 AUTH-003`, `429 AUTH-005` (gagal berturut-turut sebanyak aturan `auth.max_failed_attempts`, bawaan 5, mengunci akun selama `auth.lock_duration_minutes`, bawaan 15 menit; password benar pun ditolak selama terkunci), `429 GEN-007`.

### `POST /auth/refresh` ⚠️
Akses: publik, dengan cookie `refresh_token`. Request: tanpa body.
Response `200`: `data` = `AuthSession` (sama dengan login, token baru) + cookie baru (token lama dicabut). Dipakai FE saat halaman dimuat ulang atau access token habis.
Error: `401 AUTH-002`. Pemakaian ulang refresh token lama mencabut seluruh sesi user itu.

### `POST /auth/logout` ⚠️
Akses: login. Request: tanpa body. Response `200`: `data: null`. Sesi dicabut di server dan cookie dihapus.

### `POST /auth/change-password`
✅ Dikerjakan (lanjutan PSPDI-20; contoh lengkap di koleksi Postman). Akses: login, **termasuk user dengan `mustChangePassword=true`** (satu dari dua endpoint yang boleh dipanggil saat itu, bersama logout).
```json
{ "currentPassword": "••••", "newPassword": "••••••••••••", "newPasswordConfirmation": "••••••••••••" }
```
Kebijakan password baru dibaca dari aturan `password.min_length` / `password.max_length` (bawaan 10-128), harus berbeda dari password lama, dan harus sama dengan konfirmasi.
Response `200`: `data` = `AuthSession` baru (token baru, `mustChangePassword: false`) + cookie refresh baru. Semua sesi lama (termasuk di perangkat lain) dicabut.
Error: `422 GEN-006` (kebijakan dilanggar, atau `currentPassword` salah: **bukan 401**, supaya interceptor FE tidak mengira sesi habis). Password lama yang salah dihitung seperti login gagal dan bisa mengunci akun (`429 AUTH-005`).

**Wajib ganti password:** access token user yang `mustChangePassword=true` membawa claim `mcp`. Semua endpoint lain menjawab `403 AUTH-006` sampai password diganti.

### `POST /auth/switch-outlet`
Akses: login (dropdown "Outlet: ▾").
```json
{ "merchantId": "8d0f7780-..." }
```
Response `200`: `data` = `AuthSession` untuk outlet tujuan (token baru, `merchant`, `menus`, dan `outlets` dengan `isCurrent` diperbarui). Error: `403 AUTH-004`.

---

## 4. Dashboard dan laporan

Akses semua endpoint bagian ini: `owner` (kasir hanya `GET /dashboard/summary` bila diizinkan role). Query `range`: `today` (default), `7d`, `month`.

### `GET /dashboard/summary?range=today`
Response `200`:
```json
{
  "range": "today",
  "revenue": { "total": "8450000.00", "deltaPercent": "14.2", "avgPerReceipt": "45923.00" },
  "orders": { "total": 184, "done": 142, "inProgress": 38, "cancelled": 4 },
  "paymentMix": { "nonCashPercent": "88.4" },
  "avgServeMinutes": "4.8",
  "lastSyncedAt": "2026-12-23T03:45:00Z"
}
```
`paymentMix` ⚠️ (butuh `payment_method`); `avgServeMinutes` ⚠️ 🕓 (butuh waktu per status). Rating/NPS belum didukung ❌ 🕓.

### `GET /dashboard/sales-trend?range=today`
Response `200`:
```json
{ "points": [{ "label": "14:00", "revenue": "950000.00", "queueCount": 12 }] }
```
`label` per jam untuk `today`, per hari untuk `7d` dan `month`.

### `GET /dashboard/top-products?range=today&limit=5`
Response `200`:
```json
{ "items": [{ "productId": "b1e7c3a2-...", "name": "Kopi Susu Senopati Gula Aren", "qtySold": "68.000", "revenue": "1904000.00", "marginPercent": "71.00", "revenueSharePercent": "22.5" }] }
```

### `GET /reports/sales?from=2026-12-01&to=2026-12-23`
Response `200`:
```json
{
  "from": "2026-12-01", "to": "2026-12-23",
  "totals": { "revenue": "152300000.00", "orders": 3310, "discount": "1200000.00", "tax": "13800000.00" },
  "daily": [{ "date": "2026-12-01", "revenue": "6400000.00", "orders": 140 }]
}
```
Error: `422` bila rentang lebih dari 366 hari atau `from` > `to`.

### `GET /reports/sales/export?from=&to=`
Response `200`: file `text/csv` (`Content-Disposition: attachment`). Sel yang diawali `=`, `+`, `-`, `@` harus di-escape (CSV injection).

### `GET /reports/monthly?month=2026-10` ⚠️
Response `200`:
```json
{
  "month": "2026-10",
  "highlights": { "orders": 1285, "ordersDeltaPercent": "18.0", "revenue": "54200000.00" },
  "peakHours": [{ "label": "17.00 - 20.00", "loadPercent": 88 }],
  "topProducts": [{ "name": "Kopi Susu Ruang Tenang", "qtySold": "542.000", "deltaPercent": "15" }]
}
```
Metrik scan QR, klik Google Review, dan pengiriman WhatsApp/email ❌ 🕓.

---

## 5. Pesanan, kasir, dan KDS

### `GET /orders`
Akses: merchant. Query: `status` (bisa lebih dari satu: `status=NEW,PROCESSING`), `channel` (`POS`/`QR`), `date` (default hari ini), `search` (nomor antrean atau nama), `page`, `perPage`.
Response `200`: `Paged<Order>`. Untuk papan status, `items` tidak membawa `items[]` lengkap, hanya `itemCount`:
```json
{ "orderId": "22000000-...", "queueCode": "KT-078", "status": "NEW", "channel": "QR", "tableNo": "07", "customerName": "Kak Dimas", "note": "Kurang manis", "itemCount": 2, "totalAmount": "52800.00", "createdAt": "2026-12-23T03:42:00Z" }
```

### `GET /orders/{orderId}`
Response `200`: `Order` (lengkap dengan `items[]` dan `timeline`). Error: `404`.

### `POST /orders` ⚠️
Akses: merchant (Buat Pesanan Manual). Header opsional `Idempotency-Key` (mencegah order ganda saat klik dua kali).
```json
{
  "customerName": "Bpk. Dimas",
  "tableNo": "07",
  "note": "Kurang manis, es batu dipisah",
  "discount": 0,
  "userId": null,
  "items": [
    { "productId": "b1e7c3a2-...", "quantity": "2", "options": { "Sugar Level": "Less Sugar" }, "note": "Es dipisah" }
  ]
}
```
Server menghitung ulang harga, pajak, dan total; `quantity` yang dikirim client hanya jumlah. Nomor antrean (`queueNo`, `queueCode`) dibuat server di dalam transaksi dengan lock.
Response `201`: `Order` (`status: "NEW"`, `channel: "POS"`).
Error: `422` (produk tidak aktif, produk habis `ORD-005`, opsi tidak valid, `quantity` ≤ 0 atau terlalu besar), `409 ORD-006`.

### `PUT /orders/{orderId}`
Akses: merchant. Hanya boleh saat `status` = `NEW`.
```json
{ "customerName": "Bpk. Dimas", "tableNo": "08", "note": "Tanpa es", "items": [{ "productId": "b1e7c3a2-...", "quantity": "1", "options": {}, "note": "" }] }
```
Response `200`: `Order` (total dihitung ulang). Error: `409 ORD-002`.

### `PATCH /orders/{orderId}/status` ⚠️
Akses: merchant (Terima, Selesai, Batal).
```json
{ "status": "PROCESSING", "reason": null }
```
`reason` wajib diisi bila `status` = `CANCELLED`. Response `200`: `Order`. Error: `409 ORD-001`. Saat order menjadi `PROCESSING` atau `DONE` (kebijakan perlu disepakati), stok bahan dikurangi dari resep lewat `stock_movements`.

### `POST /orders/{orderId}/payment` ⚠️
Akses: merchant (pembayaran di kasir).
```json
{ "paymentMethod": "QRIS" }
```
Response `200`: `Order` (`paymentMethod` dan `paidAt` terisi). Error: `409 ORD-003`, `409 ORD-004`.

### `GET /orders/stream`
Akses: merchant. Server-Sent Events (`text/event-stream`) untuk KDS. Event:
```
event: order.created
data: { "orderId": "22000000-...", "queueCode": "KT-078", "channel": "QR", "status": "NEW" }

event: order.status_changed
data: { "orderId": "22000000-...", "queueCode": "KT-078", "status": "PROCESSING" }
```
Event hanya membawa ringkasan; client mengambil detail lewat `GET /orders/{orderId}`. Koneksi hanya menerima event milik merchant dari token.

### `PATCH /merchant/settings/ordering` ⚠️
Akses: merchant. Saklar "Terima Pesanan dari Meja" dan "Auto-Accept".
```json
{ "acceptingOrders": true, "autoAccept": false }
```
Response `200`: `{ "acceptingOrders": true, "autoAccept": false }`.

---

## 6. Produk dan kategori

Akses: `owner` untuk tulis; `cashier` boleh baca dan mengubah ketersediaan.

### `GET /products`
Query: `status` (`active`, `unavailable`, `inactive`), `channel` (`POS`/`QR`), `categoryId`, `search` (nama atau SKU), `page`, `perPage`.
Response `200`: `Paged<Product>` + ringkasan:
```json
{ "items": [], "pagination": {}, "summary": { "total": 38, "available": 34, "unavailable": 4, "inactive": 0 } }
```

### `GET /products/{productId}`
Response `200`: `Product`. Error: `404`.

### `POST /products`
```json
{
  "name": "Kopi Susu Senopati Gula Aren",
  "description": "Espresso double shot, susu segar, gula aren organik.",
  "categoryId": 1,
  "price": "28000.00",
  "sku": null,
  "badge": "BESTSELLER",
  "channels": ["POS", "QR"],
  "assetId": "a0000000-0000-4000-8000-000000000001",
  "options": [{ "name": "Sugar Level", "values": ["Normal", "Less Sugar", "No Sugar"] }]
}
```
`sku` kosong = dibuat otomatis ("Generate Otomatis"). `assetId` harus milik merchant yang sama. `description` maksimal 200 karakter.
Response `201`: `Product`. Error: `409 PRD-001`, `422` (kategori tidak ada, harga negatif, `assetId` bukan milik merchant).

### `PUT /products/{productId}`
Request: sama seperti `POST /products` (semua field opsional). Response `200`: `Product`. Mengubah harga **tidak** mengubah order lama (snapshot).

### `DELETE /products/{productId}`
Response `200`: `data: null`. Produk dinonaktifkan (`isActive = false`), tidak dihapus fisik.

### `POST /products/{productId}/duplicate`
Request: tanpa body. Response `201`: `Product` (nama diberi akhiran " (Salinan)", SKU baru, resep ikut disalin).

### `PATCH /products/{productId}/availability` ⚠️
Akses: merchant (Tandai Menu Habis).
```json
{ "isAvailable": false }
```
Response `200`: `Product`.

### `GET /products/{productId}/recipe`
Response `200`:
```json
{
  "productId": "b1e7c3a2-...",
  "ingredients": [{ "itemId": "c2000000-...", "itemName": "Susu Segar", "unit": "liter", "qty": "0.150", "itemPrice": "18000.00", "cost": "2700.00" }],
  "hpp": "9500.00"
}
```

### `PUT /products/{productId}/recipe`
Mengganti seluruh resep.
```json
{ "ingredients": [{ "itemId": "c2000000-...", "qty": "0.150" }, { "itemId": "c2000000-...", "qty": "0.020" }] }
```
Response `200`: seperti `GET`. Error: `422` (`qty` ≤ 0, `itemId` ganda, item bukan milik merchant).

### `GET /products/export`
Query sama dengan `GET /products`. Response `200`: `text/csv`.

### Kategori (`/categories`)
Kategori **global** dipakai semua merchant. Hanya `superadmin` yang boleh menambah, mengubah, dan menghapus; merchant hanya membaca. (Keputusan: atau merchant boleh menambah? Lihat bagian 15.)

| Endpoint | Request | Response |
|---|---|---|
| `GET /categories` | tanpa body | `200` `[Category]` |
| `POST /categories` | `{ "name": "Pastry & Snack" }` | `201` `Category`; `409` bila nama sudah ada (tidak peka huruf besar-kecil) |
| `PUT /categories/{categoryId}` | `{ "name": "Pastry" }` | `200` `Category` |
| `DELETE /categories/{categoryId}` | tanpa body | `200` `null`; `409 CAT-001` bila masih dipakai produk |

---

## 7. Inventory

Akses: `owner` (tulis), `cashier` (baca) kecuali disetel lain.

### `GET /items`
Query: `search`, `stockStatus` (`OK`/`LOW`/`OUT`), `warehouseId`, `page`, `perPage`. Response `200`: `Paged<Item>`.

### `POST /items`
```json
{ "name": "Susu Segar", "unit": "liter", "minStock": "5.000", "price": "18000.00" }
```
Stok awal tidak diisi di sini; gunakan `POST /stock-movements` dengan `IN`. Response `201`: `Item`.

### `GET /items/{itemId}`
Response `200`: `Item`.

### `PUT /items/{itemId}`
Field yang boleh diubah: `name`, `unit`, `minStock`, `price`. **Tidak boleh mengubah stok.** Response `200`: `Item`. Mengirim field stok → `422`.

### `DELETE /items/{itemId}`
Response `200`: `null` (dinonaktifkan). Error: `409 INV-001` bila masih dipakai resep produk aktif.

### `GET /items/{itemId}/stocks`
Response `200`:
```json
{ "itemId": "c2000000-...", "stocks": [{ "warehouseId": "e4000000-...", "warehouseName": "Gudang Depan", "currentStock": "5.000" }, { "warehouseId": "e4000000-...", "warehouseName": "Gudang Belakang", "currentStock": "20.250" }] }
```

### `GET /stock-movements`
Query: `itemId`, `warehouseId`, `action`, `from`, `to`, `page`, `perPage`. Response `200`: `Paged<StockMovement>`.

### `POST /stock-movements`
```json
{ "itemId": "c2000000-...", "warehouseId": "e4000000-...", "action": "IN", "quantity": "10.000", "itemPrice": "18000.00", "note": "Restock mingguan" }
```
Perubahan `item_stocks` dan pencatatan `stock_movements` dilakukan dalam **satu transaksi**. Unit diambil dari item.
Response `201`: `StockMovement`. Error: `422 INV-002` (hasil stok negatif), `422` (item dan gudang bukan milik merchant yang sama).

### Gudang (`/warehouses`)

| Endpoint | Request | Response |
|---|---|---|
| `GET /warehouses` | tanpa body | `200` `[Warehouse]` |
| `POST /warehouses` | `{ "name": "Gudang Depan", "address": "Jl. Senopati No. 1" }` | `201` `Warehouse` |
| `PUT /warehouses/{warehouseId}` | `{ "name": "...", "address": "...", "isActive": true }` | `200` `Warehouse` |

---

## 8. Tampilan, profil toko, dan asset

### `GET /templates`
Akses: merchant. Hanya yang diizinkan plan merchant. Response `200`:
```json
{
  "layouts": [
    { "templateId": 1, "name": "Foto Besar Dominan", "filePath": "layouts/a" },
    { "templateId": 2, "name": "Kartu & Grid Rapi", "filePath": "layouts/b" },
    { "templateId": 3, "name": "Minimalis Tipografi", "filePath": "layouts/c" }
  ],
  "themes": [
    { "themeKey": "warm-amber", "name": "Warm Amber" },
    { "themeKey": "forest-teal", "name": "Forest Teal" }
  ]
}
```
⚠️ bentuk akhir bergantung keputusan #6.

### `GET /merchant/appearance` dan `PUT /merchant/appearance` ⚠️
`GET` → `Appearance`. `PUT`:
```json
{ "templateId": 1, "themeKey": "warm-amber", "showCover": true, "showBadge": true }
```
Response `200`: `Appearance`. Error: `403 APR-001`.

### `DELETE /merchant/appearance` ⚠️
Reset Default. Response `200`: `Appearance` (nilai default).

### `GET /merchant/info`
✅ Dikerjakan (PSPDI-10). Akses: `owner`, `cashier`. Identitas merchant milik user yang login; **tidak ada parameter `merchantId`**, merchant selalu dari token (isolasi tenant). `data`: `{ merchantId, name, slug, status, statusName, planId, planName, isBranch }`. Error: `403 GEN-003` (user platform), `403 AUTH-003` (merchant ditangguhkan atau nonaktif, dicek tiap request), `403 AUTH-006`.

### `GET /merchant/profile` dan `PUT /merchant/profile` ⚠️
`GET` → `MerchantProfile`. `PUT` menerima field `MerchantProfile` kecuali `slug`, `timezone`, `acceptingOrders`, `autoAccept`. Contoh:
```json
{
  "name": "Kopi Ruang Tenang",
  "tagline": "Tempat singgah & racikan kopi spesialti.",
  "address": "Jl. Senopati No. 1",
  "logoAssetId": "a0000000-...",
  "coverAssetId": null,
  "openingHours": [{ "day": "MON", "open": "08:00", "close": "22:00" }],
  "links": { "instagram": "@kopiruangtenang", "whatsapp": "6281234567890", "googleReview": "https://g.page/r/xxxx" },
  "wifi": { "ssid": "RuangTenang-Guest", "password": "kopienak123" },
  "taxPercent": 10
}
```
Response `200`: `MerchantProfile`. Error: `422` (nama > 35 karakter, URL tidak valid, `taxPercent` di luar 0–100).

### Asset

| Endpoint | Request | Response |
|---|---|---|
| `GET /assets` | query `page`, `perPage` | `200` `Paged<Asset>` |
| `POST /assets` | `multipart/form-data`, field `file` | `201` `Asset` |
| `DELETE /assets/{assetId}` | tanpa body | `200` `null`; `409 AST-001` bila dipakai produk, logo, atau sampul |

Aturan upload: JPG, PNG, atau WebP; maksimum 5 MB; tipe file dicek dari **isi file**, bukan ekstensi; nama file diacak oleh server; SVG ditolak; gambar di-encode ulang; ada kuota per plan. Error: `413 AST-002`, `415 AST-003`.

---

## 9. Meja dan QR ⚠️

Akses: `owner`.

| Endpoint | Request | Response |
|---|---|---|
| `GET /tables` | tanpa body | `200` `[Table]` |
| `POST /tables` | `{ "tableNo": "07" }` | `201` `Table`; `409` bila nomor meja sudah ada; `403 TBL-002` bila melewati batas plan (mis. Standard maks. 15 meja) |
| `PUT /tables/{tableId}` | `{ "tableNo": "08", "isActive": true }` | `200` `Table` |
| `DELETE /tables/{tableId}` | tanpa body | `200` `null` (dinonaktifkan) |
| `POST /tables/{tableId}/rotate-token` | tanpa body | `200` `Table` dengan `qrUrl` baru; URL lama langsung tidak berlaku |
| `GET /tables/{tableId}/qr` | query `format=png\|svg` | `200` gambar QR dari `qrUrl` |

---

## 10. Pengguna, role, loyalty, langganan, audit

Menu-menu ini ada di sidebar tetapi **tidak ada layar detailnya** di export Stitch. Bagian ini berasal dari ERD, bukan dari tampilan.

### Pengguna (`/users`)
Akses: `owner`.

| Endpoint | Request | Response |
|---|---|---|
| `GET /users` | query `search`, `roleId`, `isActive`, `page`, `perPage` | `200` `Paged<User>` (hanya staf, tanpa customer) |
| `POST /users` | `{ "name": "Sarah", "email": "sarah@x.id", "phone": "0811...", "roleId": 3 }` | `201` `{ "user": User, "initialPassword": "Xy7-...", "mustChangePassword": true }`; `initialPassword` hanya tampil sekali. `409 USR-001` |
| `PUT /users/{userId}` | `{ "name": "...", "phone": "...", "roleId": 3 }` | `200` `User`. Tidak bisa mengubah role diri sendiri |
| `PATCH /users/{userId}/active` | `{ "isActive": false }` | `200` `User`. Sesi user dicabut. Tidak bisa menonaktifkan diri sendiri |
| `POST /users/{userId}/reset-password` | tanpa body | `200` `{ "initialPassword": "Qw3-...", "mustChangePassword": true }` |

`roleId` yang boleh dipilih terbatas pada role merchant (bukan `superadmin`).

### Role dan menu
Akses: `owner` untuk baca; perubahan menu role hanya `superadmin` (karena memengaruhi semua merchant).

| Endpoint | Request | Response |
|---|---|---|
| `GET /roles` | tanpa body | `200` `[{ "roleId": 2, "name": "owner" }]` |
| `GET /menus` | tanpa body | `200` `[{ "menuId": "66000000-...", "name": "Produk", "description": "Manajemen produk" }]` |
| `GET /roles/{roleId}/menus` | tanpa body | `200` `{ "roleId": 3, "menuIds": ["66000000-..."] }` |
| `PUT /roles/{roleId}/menus` | `{ "menuIds": ["66000000-...", "66000000-..."] }` | `200` `{ "roleId": 3, "menuIds": [...] }` |

### Loyalty (`/loyalty/members`)
Akses: merchant. Customer disimpan di `users` dengan `is_customer = 'Y'` dan `merchant_id = null`; poin per merchant ada di `loyalty_members`.

| Endpoint | Request | Response |
|---|---|---|
| `GET /loyalty/members` | query `phone` (cari persis), `search`, `page`, `perPage` | `200` `Paged<LoyaltyMember>` |
| `POST /loyalty/members` | `{ "name": "Budi", "phone": "081298765432", "goalCount": 10, "description": "Beli 10 gratis 1" }` | `201` `LoyaltyMember`. Bila no. HP sudah terdaftar sebagai customer, dipakai ulang (tidak membuat user baru). `409` bila sudah member di merchant ini |
| `PUT /loyalty/members/{loyaltyMemberId}` | `{ "goalCount": 12, "description": "..." }` | `200` `LoyaltyMember` |

Penambahan `currentCount` terjadi otomatis saat order dengan `userId` member menjadi `DONE` (bukan lewat endpoint).

### Langganan
Akses: `owner`.

`GET /merchant/subscription` → `200`:
```json
{
  "plan": { "planId": 2, "name": "Growth", "price": "390000.00", "discount": 0 },
  "status": "ACTIVE",
  "currentPeriodStart": "2026-01-01T00:00:00Z",
  "currentPeriodEnd": "2026-12-31T23:59:59Z"
}
```

### Audit log
Akses: `owner`.

✅ Dikerjakan (PSPDI-22). `GET /audit-logs`: owner, hanya log merchant sendiri (merchant dari token; `merchantId` dari client diabaikan). Query `userId`, `action`, `targetType`, `targetId`, `from`, `to`, `page`, `perPage`. Response `200`: `Paged<AuditLog>`. Isi log tidak memuat password, token, atau data kartu.

---

## 11. Halaman publik pelanggan (tanpa login)

Semua endpoint di bagian ini:
- tidak memakai token login, tapi **wajib rate limit** per IP, per meja, dan per merchant;
- hanya mengembalikan data yang tampil di layar pelanggan (tanpa `merchantId`, tanpa ID internal selain `productId` dan `orderId`);
- hanya melayani merchant yang statusnya `show_public = Y` di master `merchant_statuses` (bawaan: TRIAL, ACTIVE, GRACE tampil; SUSPENDED tidak).

### `GET /public/t/{tableToken}` ⚠️
Isi URL QR/NFC. Response `200`:
```json
{
  "slug": "krt-senopati",
  "name": "Kopi Ruang Tenang",
  "tableNo": "07",
  "acceptingOrders": true
}
```
Error: `404 TBL-001` (token tidak valid atau sudah dirotasi).

### `GET /public/{slug}` ⚠️
Layar Landing. Response `200`:
```json
{
  "name": "Kopi Ruang Tenang",
  "slug": "krt-senopati",
  "tagline": "Artisan Coffee & Warm Comfort Foods",
  "logoUrl": "https://cdn.example.com/a/logo.png",
  "coverUrl": "https://cdn.example.com/a/cover.webp",
  "isOpen": true,
  "openingHours": [{ "day": "MON", "open": "08:00", "close": "22:00" }],
  "links": { "instagram": "@kopiruangtenang", "whatsapp": "6281234567890", "googleReview": "https://g.page/r/xxxx" },
  "wifi": { "ssid": "RuangTenang-Guest", "password": "kopienak123" },
  "appearance": { "templateId": 1, "filePath": "layouts/a", "themeKey": "warm-amber", "showCover": true, "showBadge": true },
  "taxPercent": 10,
  "acceptingOrders": true
}
```
Keputusan #8: `wifi.password` tampil ke siapa saja yang punya link toko.

### `GET /public/{slug}/menu`
Query opsional: `search`. Response `200`:
```json
{
  "categories": [{ "categoryId": 1, "name": "Kopi Signature" }],
  "products": [
    {
      "productId": "b1e7c3a2-...",
      "name": "Kopi Susu Senopati Gula Aren",
      "description": "Espresso double shot, susu segar, gula aren organik.",
      "categoryId": 1,
      "price": "28000.00",
      "imageUrl": "https://cdn.example.com/a/kopi-susu.webp",
      "badge": "BESTSELLER",
      "isAvailable": true,
      "options": [{ "name": "Sugar Level", "values": ["Normal", "Less Sugar", "No Sugar"] }]
    }
  ]
}
```
Hanya produk aktif dengan `channels` berisi `QR`. Produk yang habis tetap tampil dengan `isAvailable: false`. Tidak ada HPP, SKU, atau resep.

### `POST /public/{slug}/orders` ⚠️
Header: `Idempotency-Key: <uuid>` (wajib).
```json
{
  "tableToken": "9f8e7d6c5b4a3210",
  "customerName": "Kak Dimas",
  "note": "Antar berbarengan ya mas",
  "items": [
    { "productId": "b1e7c3a2-...", "quantity": 1, "options": { "Sugar Level": "Less Sugar" }, "note": "" },
    { "productId": "b1e7c3a2-...", "quantity": 1, "options": {}, "note": "Hangatkan" }
  ]
}
```
Batas: `items` maksimum 30 baris, `quantity` per baris maksimum 20 (angka bulat), `note` maksimum 200 karakter. Harga, pajak, dan total dihitung server dari data produk.
Response `201`:
```json
{
  "orderId": "22000000-0000-4000-8000-000000000001",
  "queueCode": "KT-078",
  "status": "NEW",
  "tableNo": "07",
  "customerName": "Kak Dimas",
  "items": [{ "name": "Kopi Susu Senopati Gula Aren", "quantity": "1.000", "unitPrice": "28000.00", "options": { "Sugar Level": "Less Sugar" }, "note": "", "totalAmount": "28000.00" }],
  "subtotal": "48000.00",
  "taxAmount": "4800.00",
  "totalAmount": "52800.00",
  "estimateMinutes": { "min": 10, "max": 15 },
  "accessToken": "ot_6b1f...",
  "payAtCashier": true
}
```
`accessToken` hanya dikembalikan **sekali** di sini dan dipakai untuk membaca status order.
Error: `404 TBL-001`, `409 ORD-007` (saklar terima pesanan mati), `422 ORD-005`, `422` (opsi atau jumlah tidak valid), `429 GEN-007`.

### `GET /public/{slug}/orders/{orderId}` ⚠️
Header: `X-Order-Token: ot_6b1f...` (wajib). Response `200`:
```json
{
  "orderId": "22000000-...",
  "queueCode": "KT-078",
  "status": "PROCESSING",
  "customerName": "Kak Dimas",
  "tableNo": "07",
  "items": [{ "name": "Kopi Susu Senopati Gula Aren", "quantity": "1.000", "options": { "Sugar Level": "Less Sugar" }, "totalAmount": "28000.00" }],
  "totalAmount": "52800.00",
  "timeline": [{ "status": "NEW", "at": "2026-12-23T03:42:00Z" }, { "status": "PROCESSING", "at": "2026-12-23T03:43:00Z" }],
  "estimateMinutes": { "min": 10, "max": 15 },
  "paid": false
}
```
Token salah atau tidak ada → `404` (bukan 401/403, supaya `orderId` tidak bisa ditebak keberadaannya). Klien melakukan polling tiap beberapa detik.

### `POST /public/{slug}/call-waiter` 🕓
```json
{ "tableToken": "9f8e7d6c5b4a3210" }
```
Response `202`: `data: null`. Rate limit sangat ketat (mis. 1 panggilan per meja per 2 menit).

---

## 12. Superadmin platform

Akses semua endpoint bagian ini: `superadmin`. Disarankan login dan jaringan dipisah dari merchant, dan semua aksi masuk audit.

### `GET /platform/merchants`
Query: `search` (nama atau slug), `planId`, `status`, `sort` (`name`, `-createdAt`, `periodEnd`), `page`, `perPage`. Response `200`: `Paged<PlatformMerchant>`.

### `GET /platform/merchants/summary`
Response `200`:
```json
{ "total": 24, "newThisMonth": 3, "active": 19, "activePercent": "79", "trial": 3, "grace": 2 }
```

### `POST /platform/merchants`
✅ PSPDI-20. Tambah Toko, sekaligus membuat akun owner (dalam satu transaksi).
```json
{
  "name": "Kopi Ruang Tenang Senopati",
  "slug": "krt-senopati",
  "planId": 2,
  "status": "TRIAL",
  "currentPeriodStart": "2026-12-23T00:00:00Z",
  "currentPeriodEnd": "2027-01-22T23:59:59Z",
  "templateId": 1,
  "themeKey": "warm-amber",
  "isBranch": false,
  "masterMerchantId": null,
  "owner": { "name": "Ahmad Fauzi", "email": "ahmad@kopiruangtenang.id", "phone": "081234567890" }
}
```
Response `201`: `{ "merchant": PlatformMerchant, "owner": User, "initialPassword": "Xy7-...", "mustChangePassword": true }`; `initialPassword` hanya tampil sekali.
Error: `409 PLT-001`, `409 USR-001`, `422` (slug tidak valid: huruf kecil, angka, tanda hubung; `masterMerchantId` wajib bila `isBranch`).

### `GET /platform/merchants/{merchantId}`
✅ PSPDI-20. Response `200`: `PlatformMerchant`.

### `DELETE /platform/merchants/{merchantId}`
✅ PSPDI-20. Menonaktifkan merchant (soft delete): `isActive=false`, login user merchant ditolak (`AUTH-003`), semua refresh token user-nya dicabut. Idempoten. Response `200`: `data: null`.

### `PUT /platform/merchants/{merchantId}`
✅ Dikerjakan di PSPDI-20 (contoh lengkap di koleksi Postman). Field yang boleh diubah: `name`, `queuePrefix` (`""` menghapus), `templateId`, `isActive`, `currentPeriodStart`, `currentPeriodEnd`; yang tidak dikirim tidak diubah (`themeKey` menunggu keputusan #6). **`slug` tidak bisa diubah** (QR sudah tercetak). Response `200`: `PlatformMerchant`.

### `PUT /platform/merchants/{merchantId}/plan`
```json
{ "planId": 3 }
```
Response `200`: `PlatformMerchant`. Error: `404` (plan tidak ada). Aksi dicatat di audit.

### `GET /platform/merchant-statuses`
✅ Dikerjakan. Master status merchant untuk dropdown dan filter: `data: { items: [{ statusCode, name, description, allowLogin, showPublic, selectableOnCreate, sortOrder }] }`.

### `PUT /platform/merchants/{merchantId}/status`
```json
{ "status": "SUSPENDED", "reason": "Tagihan belum dibayar" }
```
Response `200`: `PlatformMerchant`. Saat `SUSPENDED`, login user merchant ditolak dan halaman publiknya tidak tampil.

### `GET /platform/audit-logs`
✅ Dikerjakan (PSPDI-22). Superadmin, seluruh merchant. Query: `merchantId`, `userId`, `action`, `targetType`, `targetId`, `from`, `to` (RFC3339 atau `YYYY-MM-DD`; tanggal `to` berlaku sampai akhir hari itu), `page`, `perPage`. Terbaru dulu. Response `200`: `Paged<AuditLog>`. Hanya baca: tidak ada POST/PUT/PATCH/DELETE.

Aksi yang dicatat: `AUTH_LOGIN`, `AUTH_LOGIN_FAILED`, `AUTH_ACCOUNT_LOCKED`, `AUTH_LOGOUT`, `AUTH_PASSWORD_CHANGED`, `AUTH_REFRESH_REUSE`, `MERCHANT_CREATED`, `MERCHANT_UPDATED` (dengan nilai sebelum/sesudah per field), `MERCHANT_DEACTIVATED`, `MERCHANT_REACTIVATED`. Gagal menulis log hanya dilaporkan di log aplikasi dan tidak menggagalkan aksi user. Login dengan email yang tidak terdaftar tidak dicatat (tidak ada user untuk dikaitkan).

### Ditunda
`GET /platform/dashboard/*` (MRR, ARPU, churn, onboarding), billing, VA, invoice ⚠️ 🕓; inventori kartu NFC dan kesehatan server ❌ 🕓.

---

## 13. Perbedaan dengan contract v3.1 (PSPDI-52)

**Dibuang atau diubah**
- `POST /auth/register`, `POST /auth/forgot-password`, `POST /auth/reset-password` (tidak ada layarnya; diganti `change-password` dan reset oleh admin)
- `PUT /items/{id}` yang boleh mengubah `currentStock`
- Ganti `slug` lewat `PUT /merchant`
- `GET /plans` publik
- Akses menu lewat `menu.user_id` → `role_menus` dan `plan_menus`
- "Tidak ada kategori" → kategori ada
- Order satu produk → `order_items`
- Uang sebagai angka → string desimal
- Kode respons `GEN-00` yang sama untuk semua error → kode per modul tiga digit (`AUTH-001`, `ORD-001`, dan seterusnya) dengan katalog tetap (bagian 1.4)
- `GET /auth/me` dan `GET /users/me/menu-access` → dihapus; data profil, menu, dan outlet dikirim di response login dan refresh (`AuthSession`)

**Ditambahkan** (tidak ada di contract)
- Pergantian outlet, ganti password, kelola pengguna dan role, loyalty, meja dan QR
- Dashboard operasional merchant dan laporan
- Gudang dan stok per gudang
- Order manual, perubahan status, pembayaran di kasir, SSE untuk KDS
- Duplikat produk, ekspor CSV, ketersediaan produk
- Audit log per merchant

---

## 14. Perubahan ERD yang dibutuhkan

**Sudah dikerjakan di database (migrasi 006-008):** `sessions`, `users.failed_login_attempts`, `users.locked_until`, `users.must_change_password`, master `merchant_statuses` (FK dari `merchants.status`), dan aturan validasi di `system_configs`.

**Aturan validasi di `system_configs`** (dibaca BE, di-cache 1 menit, nilai tak valid diganti bawaan dengan peringatan di log):

| `config_key` | Bawaan |
|---|---|
| `merchant.slug.pattern` | `^[a-z0-9]+(-[a-z0-9]+)*$` (selalu dibatasi `a-z`, `0-9`, `-`) |
| `merchant.slug.min_length` / `merchant.slug.max_length` | `3` / `50` |
| `merchant.slug.reserved` | `api,admin,public,platform,health,healthz,auth,static,assets,www` |
| `password.min_length` / `password.max_length` | `10` / `128` (minimum mutlak 8) |
| `auth.max_failed_attempts` | `5` |
| `auth.lock_duration_minutes` | `15` |

Prinsip: validasi bisnis ada di BE, bukan constraint database. Constraint database hanya untuk integritas struktural (PK, FK, unik, NOT NULL, daftar nilai Y/N).

**Masih dibutuhkan:**

| Kebutuhan | Perubahan |
|---|---|
| Sesi login | ✅ Tabel `sessions` (refresh token ter-hash, kedaluwarsa, dicabut): migrasi 006 (PSPDI-9) |
| Ganti password pertama | ✅ `users.must_change_password`: migrasi 006 (PSPDI-9). Juga `failed_login_attempts` dan `locked_until` untuk penguncian |
| Pajak PB1 | `orders.tax_amount`; persentase pajak per merchant |
| Pembayaran di kasir | `orders.payment_method`, `orders.paid_at` |
| Tamu tanpa akun | `orders.customer_name` |
| Sumber order | `orders.channel` (`POS`/`QR`) |
| Waktu penyajian | Waktu per perubahan status (tabel riwayat status order) |
| Akses order publik | `orders.access_token_hash` |
| Meja dan QR | Tabel `tables` (`merchant_id`, `table_no`, `qr_token`), `orders.table_id` |
| Produk | `products.sku`, `badge`, `channels`, `is_available`, `options jsonb` |
| Profil dan pengaturan toko | Tabel pengaturan per merchant (logo, sampul, tagline, alamat, jam buka, tautan, Wi-Fi, pajak, zona waktu, terima pesanan, auto-accept) |
| Tema | Keputusan #6: 30 baris `templates`, atau layout di `templates` + `merchants.theme_key` |
| Audit per merchant | `audit_logs.merchant_id` |
| Idempotensi order | Penyimpanan `Idempotency-Key` per merchant |

---

## 15. Keputusan yang masih terbuka

1. **Sesi login**: access token 15 menit + refresh token cookie httpOnly (dipakai di dokumen ini), atau satu token berumur panjang.
2. **Order dari QR**: token per meja + token akses order (dipakai di dokumen ini).
3. **Pajak dan pembayaran**: tambah `tax_amount`, `payment_method`, `paid_at` sekarang.
4. **Opsi produk** (gula, es): kolom `options jsonb` di `products` (dipakai di dokumen ini), atau tabel sendiri.
5. **Pergantian outlet**: owner di merchant pusat boleh mengakses semua cabangnya (`master_branch_id`), kasir hanya outlet sendiri.
6. **Tema**: 30 baris di `templates`, atau layout di `templates` + warna di `merchants.theme_key` (dipakai di dokumen ini).
7. **Scope fase 2**: bagian bertanda ❌ dan 🕓 dikeluarkan dulu.
8. **Wi-Fi tamu**: tampil di halaman publik beserta passwordnya. Siapa pun yang punya link toko bisa membacanya. Boleh, atau hanya tampil untuk pelanggan yang sudah membuat order?
9. **Kategori global**: hanya `superadmin` yang boleh menambah, atau tiap merchant boleh menambah kategori baru (yang lalu terlihat oleh merchant lain)?
10. **Kapan stok bahan dikurangi**: saat order `PROCESSING`, saat `DONE`, atau saat dibayar.
11. ~~**Status merchant yang boleh tampil publik**~~ **Diputuskan**: ditentukan flag `show_public` di master `merchant_statuses`; bawaan GRACE tampil, SUSPENDED tidak. Bisa diubah tanpa deploy.
12. ~~**Format `code`**~~ **Diputuskan**: string `<MODUL>-<NNN>` (contoh `AUTH-001`), `000` = sukses (bagian 1.3 dan 1.4).
13. ~~**`GET /auth/me`**~~ **Diputuskan**: tidak ada; data profil di response login dan refresh.

---

## 16. Urutan pengerjaan yang disarankan

1. Auth (login, refresh, logout, change-password, switch-outlet) + envelope dan katalog `code`
2. Kategori, produk, asset
3. Order manual + status + KDS (SSE)
4. Meja/QR + halaman publik
5. Inventory (item, gudang, stock movement)
6. Dashboard dan laporan
7. Pengguna, role, loyalty, langganan
8. Panel platform

Dengan urutan ini, layar yang pertama bisa dipakai kasir (produk, order, KDS) sudah jalan di tahap 3.
