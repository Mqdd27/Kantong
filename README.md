<p align="center"><img src="docs/logo.png" width="96" alt="" /></p>

<h1 align="center">Kantong</h1>

Money manager pribadi yang self-hosted. Email notifikasi bank/broker dibaca otomatis oleh agent, disimpan lewat API, dan langsung muncul realtime di PWA.

Satu binary Go (API + SQLite + SSE + PWA Svelte yang di-embed), image Docker ±22 MB, RAM idle ±3 MB.

**[Coba demo →](https://mqdd27.github.io/Kantong/)**

> 🤖 **Setup pakai AI agent:** kasih [docs/AGENT-SETUP.md](docs/AGENT-SETUP.md) ke Claude Code, Codex, atau agent lain. Contoh prompt:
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

- **Transaksi** masuk/keluar/transfer, pencarian, split ke beberapa kategori, ekspor Excel dengan filter tanggal, kategori, dan rekening.
- **Multi-currency**: dikonversi ke IDR pakai kurs hari itu.
- **Budget bulanan** total dan per kategori, sisa bisa dibelanjakan, jatah per hari.
- **Transaksi berulang**: gaji, langganan, cicilan; otomatis atau manual.
- **Aset & utang**: rekening, valas, saham, obligasi/SBN, reksa dana, emas, kripto, kartu kredit, paylater. Total kekayaan bersih, untung/rugi, saldo ikut transaksi.
- **Kalender & Analitik**: pengeluaran per hari, cashflow, tren, dan pendapat AI (opsional).
- **Review & aturan**: transaksi yang kurang yakin dicek sekali tap; koreksi bisa jadi aturan merchant → kategori.
- **Foto struk → transaksi** lewat Telegram, Share di Android (install lewat Chrome), atau Apple Shortcut di iPhone.
- **Notifikasi**: Telegram dan push, plus rekap harian.
- **Asisten AI (opsional)**: chat dengan agent Hermes kamu langsung dari app.
- **Realtime**: transaksi baru langsung muncul di semua perangkat yang terhubung.
- **Dark mode**: mengikuti setelan sistem.

Detail tiap fitur: **[docs/fitur.md](docs/fitur.md)**.

| Budget | Aset |
|---|---|
| ![Budget](docs/screenshots/budget.png) | ![Aset](docs/screenshots/assets.png) |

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

- Email yang sudah tercatat dilewati sebelum LLM jalan, dan `source_ref` (Message-ID) unik, jadi tidak ada transaksi dobel.
- `confidence < 0.7` dan transfer tanpa tujuan masuk antrian Review.

Agent-nya [Hermes](https://github.com/NousResearch/hermes-agent), skill-nya di [`hermes/`](hermes):

| Panduan | Isi |
|---|---|
| [docs/hermes-email.md](docs/hermes-email.md) | Email bank → Hermes, cron, akun tambahan (bagian 8) |
| [docs/hermes-assets.md](docs/hermes-assets.md) | Update aset dari screenshot portofolio di Telegram |
| [docs/hermes-receipt.md](docs/hermes-receipt.md) | Catat transaksi dari foto struk |
| [docs/shared-kantong.md](docs/shared-kantong.md) | Kantong bersama |

## Run

```sh
cp .env.example .env        # isi tiap secret: openssl rand -hex 32
docker compose up -d --build
curl http://127.0.0.1:8080/healthz   # -> ok
```

| Env | Default | Keterangan |
|---|---|---|
| `API_TOKEN` | – | Bearer token untuk agent/script (akun pertama) |
| `APP_USER` / `APP_PASSWORD` | `owner` / – | Akun pertama, dibuat sekali saat start pertama |
| `SESSION_SECRET` | – | Minimal 32 karakter. Menggantinya mengeluarkan semua perangkat dan memutus bot Telegram per akun |
| `HOST_BIND` / `HOST_PORT` | `127.0.0.1` / `8080` | Alamat & port yang di-publish compose |
| `COOKIE_SECURE` | `true` | `false` hanya untuk akses HTTP biasa (PWA tidak bisa di-install) |
| `TELEGRAM_BOT_TOKEN` / `TELEGRAM_CHAT_ID` | – | Notifikasi transaksi; kosong = mati |
| `DAILY_RECAP` | `21:00` | Jam (WIB) rekap harian ke Telegram; `off` = mati |
| `HERMES_API_URL` / `HERMES_API_KEY` / `CHAT_MODELS` | – | Asisten AI (opsional), lihat [docs/fitur.md](docs/fitur.md) |
| `FX_URL` / `GOLD_URL` / `CRYPTO_URL` | frankfurter / gold-api / indodax | Sumber kurs, harga emas, harga kripto |
| `DB_PATH` / `PORT` | `/data/money.db` / `8080` | Di dalam container |

Perubahan `.env` baru terpakai setelah `docker compose up -d --force-recreate`.

### Akun

```sh
docker compose exec money /money-manager adduser budi   # akun baru + API token
docker compose exec money /money-manager passwd budi    # reset password
docker compose exec money /money-manager token budi     # API token tambahan
```

Data tiap akun terpisah penuh. Login salah 5x mengunci username 15 menit.

### Dev

Monorepo npm workspaces: `apps/api` (Go) dan `apps/web` (Svelte PWA, di-embed ke binary).

```sh
npm ci
npm run build                                # web lalu api → apps/api/kantong
npm test                                     # go test + vitest
set -a; . ./.env; set +a
DB_PATH=./money.db npm run dev               # go run + Vite (proxy /api ke :8080)
```

## API

Semua `/api/*` butuh `Authorization: Bearer $API_TOKEN` atau cookie sesi dari `POST /api/login`. Daftar endpoint dan contoh `curl`: **[docs/api.md](docs/api.md)**.

## Backup & Restore

Backup otomatis tiap hari jam 03:00 WIB ke `/data/backups/money-YYYY-MM-DD.db` (14 terakhir disimpan, tanpa stop app). Salin ke laptop (bisa dipasang di cron):

```sh
ssh user@server "docker cp kantong-money-1:/data/backups -" | tar -x -C ~/Backups/kantong
```

Restore:

```sh
docker compose stop
docker run --rm -v kantong_money-data:/data alpine sh -c \
  'cp /data/backups/money-2026-11-08.db /data/money.db && rm -f /data/money.db-wal /data/money.db-shm && chown 65532:65532 /data/money.db'
docker compose start
```

## Limitasi

- Kantong tidak terhubung langsung ke rekening, jadi bunga, biaya admin, atau belanja tanpa email baru tercatat saat saldo di-update (selisihnya masuk Review sebagai Penyesuaian).
