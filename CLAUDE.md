# KASORA: aturan kerja

Repo ini publik. Jangan commit rahasia, data perusahaan lain, file ERD txt, atau `.env`.

## Postman collection (wajib)
File: `docs/postman/KASORA.postman_collection.json` (Postman Collection v2.1, bisa di-import langsung).

1. Setiap endpoint baru **harus** ditambahkan ke file ini pada commit yang sama dengan endpointnya.
   Perubahan pada endpoint yang sudah ada (path, field, kode error) juga memperbarui koleksinya.
2. Tiap request punya contoh **request** (body/query/header) dan contoh **response** (`response[]`):
   minimal satu sukses dan satu contoh untuk tiap error khas endpoint itu.
3. Pakai variabel `{{baseUrl}}` dan `{{accessToken}}`; jangan menulis token, password, atau secret asli.
   Nilai contoh adalah data karangan (email `*.test`, ID contoh).
4. Kelompokkan per folder modul (Auth, Platform > Merchants, dst.). Request login menyimpan
   `accessToken` ke variabel koleksi lewat test script.
5. Pastikan JSON valid sebelum commit.

## Alur tiket
Mengikuti aturan global: branch per tiket, merge lokal ke `main`, lalu push.
Response API memakai envelope `{status, code, message, data}`; `code` berformat `<MODUL>-<NNN>` (mis. `AUTH-001`), `<MODUL>-000` berarti sukses.
