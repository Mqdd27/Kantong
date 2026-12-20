# API Kantong

Semua endpoint `/api/*` butuh `Authorization: Bearer $API_TOKEN` (bertindak sebagai akun pertama) atau cookie sesi dari `POST /api/login` (`{"username","password"}`).

| Endpoint | Fungsi |
|---|---|
| `GET/POST /api/transactions`, `PATCH/DELETE /api/transactions/{id}` | Transaksi (`?month=YYYY-MM` atau `?q=cari`). Tukar valas: `type:"transfer"` + `to_account` + `to_currency` + `to_amount` (mis. IDR 16.000 → `"to_currency":"JPY","to_amount":138.62`); aset tujuan bertambah sebesar `to_amount`, kurs = `amount / to_amount`. Beli kripto: `"to_currency":"BTC","to_amount":0.01` (tanpa `to_amount` = pakai harga Indodax saat `occurred_at`); jual: `"currency":"BTC","orig_amount":0.004,"amount":4400000,"to_currency":"IDR","to_amount":4400000`. PATCH `{"to_currency":""}` menghapusnya. Kategori harus milik tipenya: PATCH yang mengganti `type` juga kirim `category` baru (mis. `"type":"transfer","category":"Transfer"`); kalau tidak, 400 dengan `valid` = kategori untuk tipe itu |
| `POST /api/transactions/{id}/split` | Pecah satu transaksi ke beberapa kategori: `{"parts":[{"category","amount","note"}]}`, totalnya harus sama. Dipanggil lagi = ganti split, satu part = gabung lagi |
| `POST /api/source-refs/check` | Message-ID mana yang belum tercatat |
| `GET /api/summary?month=` | Total masuk/keluar per kategori |
| `GET /api/categories`, `POST /api/categories`, `PATCH /api/categories/{id}`, `DELETE /api/categories/{id}` | Kategori (`id`, `name`, `type`, `custom`). POST menambah kategori `in` atau `out` (`{"name","type"}`, maks 30 karakter, tanpa karakter kontrol; 409 kalau namanya sudah ada di jenis yang sama, tanpa beda huruf besar/kecil; `transfer` tidak bisa ditambah). PATCH `{"name"}` mengganti nama kategori buatanmu (`custom: true`); transaksi, aturan, budget, dan transaksi berulang ikut berganti nama. DELETE menghapus kategori buatanmu: transaksi dan transaksi berulangnya pindah ke `Lainnya`, aturan dan budget-nya ikut terhapus; balasannya `{"moved_to","transactions","rules_deleted"}`. Kategori bawaan tidak bisa diubah atau dihapus (403) |
| `GET/POST /api/rules`, `PATCH/DELETE /api/rules/{id}` | Aturan merchant → kategori. Dicek otomatis untuk setiap transaksi `source=email` (cocok kalau merchant mengandung `pattern`, tanpa beda huruf besar/kecil; pattern terpanjang menang). POST dengan pattern yang sama menimpa aturan lama. PATCH mengubah `pattern`, `type`, atau `category` tanpa mengganti id (409 kalau pattern bentrok dengan aturan lain) |
| `GET/PUT /api/budget` | Budget bulan ini vs pengeluaran + tagihan mendatang |
| `GET/POST/PATCH/DELETE /api/recurring`, `POST /api/recurring/{id}/advance` | Transaksi berulang (`?skip=1` untuk lewati). `type:"transfer"` + `to_account` untuk cicilan/setoran ke akun sendiri |
| `GET/POST/PATCH/DELETE /api/assets`, `GET /api/assets/history`, `GET /api/assets/{id}/activity` | Aset, total kekayaan, riwayat harian, transaksi & order per aset. Utang (`kind` `credit_card`/`paylater`/`loan`) pakai `balance` negatif; `due_day` (1–31) menambah `due_date` dan `overdue` di respons |
| `POST /api/orders`, `PATCH /api/orders/{order_ref}` | Order investasi pending → success/failed |
| `GET /api/fx?currency=USD` | Konversi Kurs ke IDR. Koin + `&at=RFC3339` (mis. `currency=BTC`) = harga Indodax pada saat itu (candle 15 menit) |
| `GET /api/export?from=&to=&category=&account=` | Ringkasan ekspor: jumlah, rentang tanggal, total keluar, nama file |
| `GET /api/export.xlsx?from=&to=&category=&account=` | Export transaksi ke Excel. `from`/`to` = `YYYY-MM-DD` (WIB, inklusif; `from` setelah `to` = 400), `category` boleh berulang (`?category=Makan&category=Transport`), `account` juga boleh berulang (`?account=BCA&account=Mandiri`, tanpa beda huruf besar/kecil; cocok kalau akun asal atau tujuan transfer termasuk), `q` (opsional) mencari tanpa batas 200. `month=YYYY-MM` lama tetap jalan kalau tanpa `from`/`to`/`q`; tanpa filter = semua transaksi |
| `GET /api/events` | Stream SSE |
| `POST /api/logout` | Keluar dari perangkat ini: sesinya dihapus dan cookie dibersihkan (204). Tanpa auth, aman dipanggil berulang |
| `GET /api/me` | Akun yang login: `username`, `telegram` (`connected`, `chat_id`, `from_env`, `own_bot`, `server_bot`). Token bot tidak pernah dikirim balik |
| `PUT /api/me/password` | `{"current","new"}` (minimal 8 karakter): ganti password dari perangkat yang login (bukan API token); perangkat lain dikeluarkan. Password lama salah ikut kunci 5x/15 menit |
| `PUT /api/me/telegram` | `{"bot_token","chat_id"}`: hubungkan Telegram (dikirim pesan tes dulu). `bot_token` kosong = pakai bot server; dua-duanya kosong = putuskan |
| `GET /api/sessions` | Perangkat yang sedang login: `id`, `user_agent`, `ip`, `created_at`, `last_seen`, `current` (sesi pemanggil) |
| `DELETE /api/sessions/{id}` | Keluarkan satu perangkat (204; 404 kalau sudah tidak ada). Stream SSE-nya ikut diputus |
| `POST /api/sessions/revoke` | Keluarkan semua perangkat kecuali pemanggil (dengan `API_TOKEN`: semua perangkat). `API_TOKEN` sendiri tidak ikut dicabut; ganti nilainya di `.env` untuk memutus script |

```sh
API=http://127.0.0.1:8080; AUTH="Authorization: Bearer $API_TOKEN"

# transaksi dari email (201; 409 + id kalau source_ref sudah ada)
curl -s -H "$AUTH" -X POST $API/api/transactions -d '{
  "occurred_at":"2026-11-07T12:30:00+07:00","amount":25000,"type":"out","category":"Jajan",
  "merchant":"Indomaret","account":"BCA","source":"email","source_ref":"<abc@bank>","confidence":0.92}'

# tagihan USD: amount IDR dihitung dari kurs hari itu kalau dikosongkan
curl -s -H "$AUTH" -X POST $API/api/transactions -d '{
  "type":"out","category":"Tagihan","merchant":"Claude","source":"manual","currency":"USD","orig_amount":20}'

# order SBN: pending dulu, lalu diselesaikan dari email berikutnya
curl -s -H "$AUTH" -X POST $API/api/orders -d '{"asset":"ORI027T3","kind":"sbn","side":"buy","amount":1000000,"order_ref":"TRX-123"}'
curl -s -H "$AUTH" -X PATCH $API/api/orders/TRX-123 -d '{"status":"success"}'

curl -N -H "$AUTH" $API/api/events   # biarin kebuka, lihat event masuk
```
