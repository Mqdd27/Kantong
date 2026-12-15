---
name: finance-email
description: "Use when processing bank/broker emails into the finance API. Fetches new iCloud mail read-only, parses transactions per parsing-rules.md, posts them."
version: 1.0.0
platforms: [linux]
metadata:
  hermes:
    tags: [finance, email, imap, cron]
---
# finance-email

Turns bank/broker notification emails (Jago, Stockbit, Krom, BCA, Bibit, SeaBank) into transactions in the finance API.
Runs from cron every 10 min. Parsing rules live in `parsing-rules.md` (same dir) — **read it before parsing**.

## Config (never write secrets into this skill)
From the `.env` of this skill's Hermes profile (`~/.hermes/.env` in the default profile): `IMAP_HOST`, `IMAP_USER`, `IMAP_PASSWORD`, `FINANCE_API_URL`, `FINANCE_API_TOKEN` (sent as `Authorization: Bearer`), `TELEGRAM_HOME_CHANNEL`, `FINANCE_FWD_FROM` (your own address that manually forwards bank emails), `FINANCE_OWNER_NAME` (your name as printed on bank transfers).
State in `finance-email/` of the same profile: `skipped.json` (Message-ID -> timestamp, 7-day TTL), `pending.json` (Message-IDs fetch handed out), `finance-email.log`.
Each Hermes profile is one Kantong account: its own mailbox, token and copy of this skill. Always run the scripts at the paths below, never another profile's copy.

## Pipeline
Scripts live in `${HERMES_SKILL_DIR}/scripts/` (Python stdlib only).

1. **Fetch (script, no LLM)** — `scripts/fetch.py` (cron calls it through `scripts/finance-email-fetch.py` in the profile's home):
   IMAP read-only (`select readonly=True`, `BODY.PEEK[]`) on INBOX + Junk, `SINCE` 3 days; keeps only allowlisted senders, including the original sender of manual `Fwd:` forwards from `FINANCE_FWD_FROM`; drops Message-IDs in `skipped.json`; asks `POST /api/source-refs/check`; keeps only `unknown`.
   Its last stdout line is JSON: `{"wakeAgent": false}` when nothing is new (cron then skips the LLM and sends nothing), otherwise `{"wakeAgent": true, "data": {"emails": [...], "rules": [...], "categories": [...]}}`.
2. **Parse (you, only when woken)** — for each email in `data.emails`, apply `parsing-rules.md`.
   - Refund emails (fetch marks them `"refund": true`) -> always in / Refund (parsing-rules.md "Refund"), even when the merchant matches a rule. post.py enforces this anyway.
   - Merchant matches a rule in `data.rules` (case-insensitive *contains*) -> use that rule's `type` and `category`, `confidence` = 1.0. Check the real field names in the rules payload.
   - `category` must be a valid name for the `type` in `data.categories`.
   - A top-up or transfer into an e-wallet or investment cash account (DANA, OVO, ShopeePay, GoPay, RDN) is a `transfer` with `to_account` set to that asset, never an `out` expense. A note such as "Top up" must not decide the category.
   - Transaction fields: `occurred_at, amount, type, category, merchant, account, to_account, note, source_ref` (= Message-ID incl. `<>`), `confidence`, `needs_review` (true if confidence < 0.7, anything flagged in the rules, or type is `transfer`: see parsing-rules.md). `to_account` only for transfers between own accounts (never guess it; transfers always go to Review). No account numbers/balances anywhere.
   - Foreign-currency spend (e.g. Claude/Anthropic billed in USD): set `currency` (ISO, e.g. "USD") and `orig_amount` (e.g. 20.0).
     Set `amount` only when the email states the IDR actually debited; otherwise omit it and the API converts at that day's rate.
   - Investment order emails (Bibit/Stockbit: konfirmasi pembelian, pembelian berhasil/gagal, penjualan) -> NOT a transaction;
     put them in `orders` (see parsing-rules.md "Investment orders"). Reuse an existing name from `data.assets` when it is the same product;
     match a settlement email to `data.pending_orders` by order_ref.
   - Non-transaction emails (OTP, promo, statement, forwarding confirmation…) -> put the Message-ID in `skip`.
   - An email you cannot confidently classify either way: leave it out of both lists (it will be retried next run).
3. **Post (script)** — pipe JSON to `scripts/post.py`:
   ```
   echo '{"transactions":[{...}],"orders":[{...}],"skip":["<id>"]}' | python3 ${HERMES_SKILL_DIR}/scripts/post.py
   ```
   It ignores any Message-ID this profile's fetch didn't hand out, writes `skipped.json`, POSTs each transaction (201/409 = ok; 400 -> body logged; other errors logged and retried next run; no retries within a run), and prints `[SILENT]` (Kantong itself sends a Telegram message for every email transaction, review flag included).
4. **Final response** — output exactly what `post.py` printed on stdout (the summary or `[SILENT]`), nothing else. Cron delivers it to Telegram; `[SILENT]` suppresses delivery.

## Cron
`hermes cron` job `finance-email`, `every 10m`, `--script finance-email-fetch.py`, `--skill finance-email`, `--deliver telegram`.

## Manual run / debug
```
python3 ${HERMES_SKILL_DIR}/scripts/fetch.py      # inspect gate output
tail ${HERMES_SKILL_DIR}/../../finance-email/finance-email.log
```
