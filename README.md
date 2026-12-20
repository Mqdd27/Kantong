<p align="center"><img src="docs/logo.png" width="96" alt="" /></p>

<h1 align="center">Kantong</h1>

Money manager pribadi yang self-hosted. Notifikasi transaksi dari email bank/broker dibaca otomatis oleh agent, disimpan lewat API, dan langsung muncul realtime di PWA.

Satu binary Go (API + SQLite + SSE + PWA Svelte yang di-embed), image Docker ±22 MB, RAM idle ±3 MB.

**[Coba demo →](https://mqdd27.github.io/Kantong/)**

> 🤖 **Setup pakai AI agent:** kasih [docs/AGENT-SETUP.md](docs/AGENT-SETUP.md) ke Claude Code, Codex, atau agent lain. Agent-nya bakal setup dari server kosong sampai email bank + Hermes jalan. Contoh prompt:
>
> ```
> Baca dan ikuti https://raw.githubusercontent.com/Mqdd27/Kantong/main/docs/AGENT-SETUP.md
> untuk setup Kantong di server aku (ssh user@host). Tanya dulu kalau butuh password atau keputusan.
> ```

![Beranda](docs/screenshots/home.png)

<p align="center">
  <img src="docs/screenshots/mobile-home.png" width="260" alt="Beranda di HP" />
  <img src="docs/screenshots/mobile-budget.png" width="260" alt="Budget di HP" />
  <img src="docs/screenshots/mobile-assets.png" width="260" alt="Aset di HP" />
</p>

> Semua screenshot pakai data contoh.

## Fitur

- **Transaksi**: masuk / keluar / transfer dengan kategori. Bisa dicari di semua bulan, dikelompokkan per hari dengan total harian, dan di-export ke Excel (.xlsx) lewat ikon unduh di header halaman Transaksi: pilih rentang tanggal (awalnya bulan yang sedang dilihat), satu atau beberapa kategori, dan satu atau beberapa rekening bank/e-wallet (mis. BCA + Mandiri; transfer masuk/keluar ikut), atau semua transaksi.
- **Multi-currency**: transaksi dalam USD/SGD/JPY/... disimpan nominal aslinya, lalu dikonversi ke IDR pakai kurs pada hari itu ([frankfurter.dev](https://frankfurter.dev), data ECB).
- **Budget bulanan**: total dan per kategori, berlaku terus ke bulan berikutnya sampai diubah. Ada sisa bisa dibelanjakan (dikurangi tagihan yang akan datang), jatah per hari, dan penanda posisi bulan.
- **Transaksi berulang**: gaji, langganan, cicilan, parkir kantor. Mingguan dengan pilihan hari (mis. Sen–Jum), bulanan dengan pilihan bulan, atau tahunan. Bisa dicatat otomatis atau manual (Catat / Lewati). Jenis Transfer (dari akun → ke akun) untuk cicilan atau setoran rutin ke akun sendiri, jadi saldo kedua akun ikut berubah.
- **Aset & portofolio**: rekening, valas, saham (total), obligasi, SBN, reksa dana, emas, kripto, plus utang (lihat di bawah). Ada total kekayaan dalam IDR, alokasi per jenis, untung/rugi vs modal, target tabungan, proyeksi return obligasi/SBN (kupon dari nominal tiap bulan/3/6/12 bulan atau tanpa kupon, plus selisih pelunasan, bersih pajak 10%) sampai jatuh tempo, bunga rekening bank, dan emas dalam gram yang nilainya ikut harga emas harian, dan proyeksi return reksa dana. Saldo aset yang namanya sama dengan akun transaksi (mis. `Jago`) otomatis ikut bertambah/berkurang dari transaksi masuk/keluar/transfer (transfer antar rekening sendiri pakai `to_account`; tukar valas ke aset valas, mis. `BCA JPY`, mengisi jumlah yang diterima dan saldo valasnya ikut bertambah; beli kripto sama: transfer ke aset kripto berkode koin, mis. `Indodax BTC`, isi jumlah koin yang diterima, atau kosongkan dan koinnya dihitung dari harga Indodax pada tanggal & jam transaksi; modalnya dihitung otomatis (rata-rata harga beli) dan kartu aset menampilkan harga beli rata-rata vs harga sekarang plus untung/ruginya; jual = transfer dari aset kripto ke rekening, isi rupiah yang diterima. Nilai kripto ikut harga Indodax, atau modal kalau harganya tidak ada) sejak saldo terakhir disimpan; transaksi yang masih di Review belum dihitung. Kalau saldo rekening/e-wallet/tunai di-update manual atau dari screenshot dan beda dengan yang tercatat, selisihnya (bunga, biaya admin, belanja tanpa email) dicatat sebagai transaksi **Penyesuaian** di Review. Tap aset untuk lihat **Riwayat**-nya: semua transaksi akun itu (termasuk transfer masuk dan penyesuaian) dan order investasinya.
- **Utang**: kartu kredit, paylater, dan pinjaman disimpan sebagai saldo negatif, jadi total di Aset dan Beranda jadi **kekayaan bersih** (ada rincian aset vs utang). Belanja dengan akun kartu menambah utang; bayar tagihan = transfer dari rekening ke akun kartu (cicilan rutin: transaksi berulang jenis Transfer). Isi tanggal jatuh tempo untuk melihat sisa hari, plus tanda **Telat bayar** kalau tanggalnya lewat, masih ada utang, dan belum ada pembayaran sejak jatuh tempo sebelumnya. Bunga dan denda: update sisa utang sesuai tagihan, selisihnya masuk Review sebagai Penyesuaian.
- **Order investasi dari email**: konfirmasi pembelian dicatat *pending*, lalu email berhasil/gagal menyelesaikannya dan meng-update saldo aset.
- **Kalender**: pengeluaran per tanggal dengan warna sesuai besarnya, tagihan berulang yang akan datang, jumlah hari tanpa belanja, dan daftar transaksi per hari.
- **Analitik**: satu halaman per bulan (ikut pemilih bulan) dengan ringkasan Income/Spending/Savings rate dibanding bulan lalu; **Cashflow** (Sankey: pemasukan → total → pengeluaran per kategori + Surplus/Deficit); **Spending** (donut + daftar kategori dengan perubahan vs rata-rata 3 bulan sebelumnya); **Daily pace** (pengeluaran kumulatif per tanggal vs bulan lalu, plus selisihnya di tanggal yang sama); dan **Tren** Income vs Expense 3/6/12 bulan dengan rata-rata spending, savings rate, dan total diinvestasikan. Kalau Asisten AI aktif, ada kartu **Pendapat AI**: tombol "Minta pendapat AI" meminta Hermes mengomentari angka di rentang yang sama (3–5 poin). Server sendiri yang menghitung angkanya dan hanya mengirim ringkasan agregat (tanpa nama merchant), hasilnya tidak disimpan di riwayat Asisten, dan ikut tersembunyi saat nominal disembunyikan.
- **Review & aturan**: transaksi hasil parsing email yang kurang yakin ditandai untuk dicek sekali tap. Selama ada yang perlu direview, kartu kuning muncul di Beranda dan Transaksi (di desktop juga ada angka di sidebar). Daftar aturan dibuka dari ikon label di header Transaksi. Koreksi kategori bisa disimpan jadi aturan ("selalu kategorikan Gojek sebagai Transport"), dan email berikutnya dari merchant itu langsung masuk dengan kategori yang benar.
- **Split transaksi**: satu pembayaran dibagi ke beberapa kategori (mis. struk Indomaret = Jajan + Belanja + Tagihan) lewat tombol **Split** di transaksi. Totalnya harus pas, saldo rekening tidak berubah, dan email aslinya tetap dikenali sehingga tidak tercatat ulang. **Gabung lagi** mengembalikannya jadi satu.
- **Foto struk → transaksi**: kirim foto struk ke Hermes di Telegram, transaksi keluarnya langsung tercatat. Kalau isinya beda-beda kategori, Hermes langsung men-split per item. Di Android, foto juga bisa di-share langsung ke app Kantong dari galeri; syaratnya Kantong di-install lewat **Chrome** (⋮ → Install app), karena install dari Samsung Internet tidak muncul di menu Share. Setelah di-share, app boleh langsung ditutup: Hermes mencatatnya di server, dan hasilnya muncul di app (kalau terbuka), dikirim ke Telegram, dan jadi notifikasi HP kalau **Akun & perangkat → Notifikasi aplikasi** diaktifkan di perangkat itu.
  - **iPhone/iPad**: PWA tidak bisa jadi target Share di iOS, jadi pakai Apple Shortcut **Catat ke Kantong** dari folder [`shortcuts/`](shortcuts). Pasang dari Mac (butuh login iCloud): jalankan `shortcuts/Pasang Shortcut.command` (klik dua kali atau dari terminal), lalu **Add Shortcut**; shortcut tersinkron ke iPhone lewat iCloud. Saat setup, isi **Alamat Kantong** (mis. `https://kantong.example.com`) dan **Token** (API token akun itu, dari `API_TOKEN` atau `money-manager token <nama>`). Setelah itu: buka foto struk di Photos → Share → **Catat ke Kantong**, atau jalankan shortcut-nya langsung untuk memotret struk dengan kamera. Foto diperkecil lalu dikirim ke `POST /api/receipt`; hasilnya sama seperti share di Android (dicatat Hermes, dikirim ke Telegram).
- **Notifikasi Telegram**: setiap transaksi baru dari email dikirim ke Telegram, misalnya `Keluar Rp25.000 · Jajan · Indomaret (perlu review)`.
- **Asisten AI (opsional)**: chat di app yang dijawab oleh agent Hermes kamu, jadi memori/contexynya sama dengan Hermes yang sudah ada dan datanya dibaca lewat skill `finance-*`. Chat dibagi per sesi (agar konteks tidak tercampur), riwayatnya tersimpan di aplikasi Kantong, dan model bisa dipilih per pesan lewat `CHAT_MODELS`. Data yang dibaca (nama merchant, isi email bank) yang dijadikan sebagai data reference. Cara mengaktifkan: isi `API_SERVER_ENABLED=true`, `API_SERVER_KEY`, dan `API_SERVER_HOST` (alamat yang bisa dijangkau container Kantong, mis. IP Tailscale server) di `~/.hermes/.env`, restart Hermes gateway, lalu isi `HERMES_API_URL` (mis. `http://<ip>:8642`), `HERMES_API_KEY`, dan opsional `CHAT_MODELS` di `.env` Kantong. Catatan: lewat API, Hermes jalan dengan semua tool-nya (termasuk terminal), jadi password Kantong juga melindungi akses itu.
- **Backup harian**: salinan database tiap jam 03:00 WIB, 14 hari terakhir disimpan (Jika diset di Cron).
- **Realtime**: transaksi baru dari agent langsung muncul di semua perangkat (SSE).
- **Tampilan**: di HP ada tab bar bawah (Beranda, Transaksi, tombol **+** di tengah, Budget, Aset); Kalender dibuka dari toggle Daftar/Kalender di Transaksi, Analitik dari Beranda. Di desktop semua menu ada di sidebar kiri. Kategori dan jenis aset punya ikon berwarna, tombol mata di pojok kanan atas menyembunyikan semua nominal, mengikuti dark mode sistem, dan bisa di-install sebagai PWA.

| Budget | Aset |
|---|---|
| ![Budget](docs/screenshots/budget.png) | ![Aset](docs/screenshots/assets.png) |

![Analitik](docs/screenshots/analytics.png)

## Cara kerja

```
Email bank/broker ──▶ mailbox (IMAP, read-only)
                            │  cron tiap 10 menit
                            ▼
                     Agent (LLM) ── parsing ──▶ POST /api/transactions, /api/orders
                                                        │
                                              Go API + SQLite (WAL)
                                                        │ SSE
                                                        ▼
                                                PWA (desktop & HP)
```

- Tahap fetch berjalan tanpa LLM. Email yang `Message-ID`-nya sudah tercatat dilewati lewat `POST /api/source-refs/check`, jadi LLM cuma jalan kalau ada email baru saja.
- `source_ref` (Message-ID) bersifat unik, sehingga email yang sama tidak pernah tercatat dua kali.
- Transaksi dengan score `confidence < 0.7` otomatis masuk antrian Review.
- Transfer dari email tanpa `to_account` juga otomatis masuk Review, karena email tidak bisa membedakan pindah ke rekening sendiri dari kirim uang ke orang lain. Di Review pilih "Ke orang lain" (untuk jadi pengeluaran).

Skill agent-nya ([Hermes](https://github.com/NousResearch/hermes-agent)) ada di [`hermes/`](hermes). Cara menyambungkan email bank ke Hermes, dari bikin app password sampai cron, ada di **[docs/hermes-email.md](docs/hermes-email.md)**.

<p align="center">
  <img src="docs/screenshots/telegram-asset.jpg" width="300" alt="Kirim screenshot portofolio ke Hermes di Telegram untuk update aset" /><br />
  <sub>Pencatatan Asset (keluar/masuk/revisi) dapat dilakukan secara langsung lewat telegram</sub>
</p>

Skill kedua, [`hermes/finance-assets`](hermes/finance-assets), mengisi aset dari screenshot portofolio yang kamu kirim ke Hermes di Telegram. Panduannya ada di **[docs/hermes-assets.md](docs/hermes-assets.md)**. Skill ketiga, [`hermes/finance-receipt`](hermes/finance-receipt), mencatat transaksi dari foto struk belanja: **[docs/hermes-receipt.md](docs/hermes-receipt.md)**. Skill keempat, [`hermes/kantong-onboard`](hermes/kantong-onboard), mendaftarkan orang lain lewat chat. Skill [`hermes/kantong-recap`](hermes/kantong-recap) menjawab "rekap hari ini/kemarin" di chat, dari data yang sama dengan rekap harian otomatis. Orang itu mendapat akun Kantong, profile Hermes, dan route di bot yang sama: **[docs/hermes-email.md](docs/hermes-email.md)** bagian 8.

## Jalanin

```sh
cp .env.example .env        # isi tiap secret: openssl rand -hex 32
docker compose up -d --build
curl http://127.0.0.1:8080/healthz   # -> ok
```

| Env | Default | Keterangan |
|---|---|---|
| `API_TOKEN` | – | Bearer token untuk agent/script |
| `APP_USER` / `APP_PASSWORD` | `owner` / – | Akun pertama, dibuat sekali saat start pertama (password disimpan sebagai hash di database). Setelah itu `APP_PASSWORD` diabaikan dan boleh dihapus dari `.env` |
| `SESSION_SECRET` | – | Minimal 32 karakter, kunci HMAC untuk ID sesi di database. Menggantinya mengeluarkan semua perangkat |
| `HOST_BIND` / `HOST_PORT` | `127.0.0.1` / `8080` | Alamat & port yang di-publish compose |
| `COOKIE_SECURE` | `true` | Set `false` hanya kalau diakses lewat HTTP biasa (tanpa HTTPS, PWA tidak bisa di-install) |
| `TELEGRAM_BOT_TOKEN` / `TELEGRAM_CHAT_ID` | – | Notifikasi transaksi dari email untuk akun pertama; kosong = mati. Akun lain cukup mengisi chat ID-nya di **Akun & perangkat** untuk memakai bot ini, atau menghubungkan bot sendiri (token disimpan terenkripsi dengan kunci dari `SESSION_SECRET`; mengganti `SESSION_SECRET` berarti bot harus dihubungkan ulang) |
| `DAILY_RECAP` | `21:00` | Jam (WIB) rekap harian ke Telegram tiap akun: total keluar vs rata-rata 30 hari, kategori terbesar, budget bulan ini, dan saran (dari Hermes kalau `HERMES_API_URL` diisi, kalau tidak dari aturan sederhana). Hari tanpa transaksi tidak dikirim. `off` = mati |
| `FX_URL` | `https://api.frankfurter.dev` | Sumber kurs |
| `GOLD_URL` | `https://api.gold-api.com` | Harga emas spot (aset mata uang `XAU` = gram) |
| `CRYPTO_URL` | `https://indodax.com` | Harga kripto dalam IDR (ticker Indodax, aset kripto dengan kode koin mis. `BTC`) |
| `DB_PATH` / `PORT` | `/data/money.db` / `8080` | Di dalam container |

### Akun

Login pakai username + password. Tambah akun atau reset password dari server (password acak dicetak sekali, reset juga mengeluarkan semua perangkat akun itu):

```sh
docker compose exec money /money-manager adduser budi
docker compose exec money /money-manager passwd budi
```

Login salah 5 kali untuk satu username menguncinya 15 menit. Password bisa diganti sendiri di **Akun & perangkat**; `passwd` di server untuk yang lupa password. Data tiap akun terpisah penuh (transaksi, aset, budget, aturan, kategori buatan sendiri). `adduser` juga mencetak API token untuk akun itu (dipakai Hermes/script); token tambahan: `money-manager token <nama>`. `API_TOKEN` di `.env` tetap milik akun pertama. Chat AI di web hanya untuk akun pertama. Akun lain bisa pakai Hermes lewat Telegram dengan profile Hermes sendiri (lihat `docs/hermes-email.md` bagian 8).

Perubahan `.env` baru terpakai setelah `docker compose up -d --force-recreate`.

### Dev

Monorepo npm workspaces: `apps/api` (Go, embed `apps/api/web/dist`) dan `apps/web` (Svelte PWA, build ke `apps/api/web/dist`).

```sh
npm ci
npm run build                                # web lalu api → apps/api/kantong
npm test                                     # go test + vitest web (setelah web build)
npm test --workspace web                     # vitest saja (apps/web/src/lib/*.test.js)
set -a; . ./.env; set +a
DB_PATH=./money.db npm run dev               # go run + Vite (proxy /api ke :8080) paralel
```

## API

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

## Backup & Restore

App membuat backup sendiri tiap hari jam 03:00 WIB (dan saat start kalau backup hari itu belum ada) ke `/data/backups/money-YYYY-MM-DD.db` di volume, dengan 14 file terakhir disimpan. Backup dibuat pakai `VACUUM INTO`, jadi app tidak perlu di-stop.

Salin container ke Directory:

```sh
mkdir -p ~/Backups/kantong
ssh user@server "docker cp kantong-money-1:/data/backups -" | tar -x -C ~/Backups/kantong
```

Supaya berkala, tambahkan baris itu ke **Cronjob**.

``` sh
crontab -e
0 9 * * * ssh ... | tar ...
```

Restore:

```sh
docker compose stop
docker run --rm -v kantong_money-data:/data alpine sh -c \
  'cp /data/backups/money-2026-11-08.db /data/money.db && rm -f /data/money.db-wal /data/money.db-shm && chown 65532:65532 /data/money.db'
docker compose start
```

## Limitasi

- Kantong tidak dapat akses langsung ke rekening ataupun asset, sehingga ada kemungkinan untuk asset tidak terupdate (jika ada bunga, biaya admin, dll).
