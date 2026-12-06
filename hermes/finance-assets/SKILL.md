---
name: finance-assets
description: "Use when the user sends a screenshot (or text) of an investment/bank portfolio — Bibit, Stockbit, bank app, etc. — and wants Kantong assets created or updated from it."
version: 1.0.0
platforms: [linux]
metadata:
  hermes:
    tags: [finance, assets, kantong]
---
# finance-assets

Reads a portfolio screenshot the user sends and creates/updates assets in Kantong.
Config comes from the `.env` of this skill's Hermes profile (`~/.hermes/.env` in the default profile): `FINANCE_API_URL`, `FINANCE_API_TOKEN` (same as finance-email). Never print the token.

## Steps
1. List current assets (compact JSON, one per line):
   `python3 ${HERMES_SKILL_DIR}/scripts/assets.py`
2. Read the screenshot and build one object per product. Match an existing asset by name (same series/product, case-insensitive) and include its `id` to update it; no match → no `id` (creates one).
3. Show the user what you will write (name, values, new vs update) and wait for "ok". Then apply:
   `echo '{"assets":[{...}]}' | python3 ${HERMES_SKILL_DIR}/scripts/assets.py apply`
   It PATCHes (only the fields you send) or POSTs, and prints one result line per asset. Reply with those lines.

## Fields
`name, kind, currency (default IDR), balance, invested, note` for every asset. Numbers are plain (no "Rp", no thousand separators).
`kind`: `bank, ewallet, cash, forex, stock, bond, sbn, mutual_fund, gold, crypto, other, credit_card, paylater, loan` (check the list output for what the user already uses).

| Product | Fields |
|---|---|
| Government bond FR/PBS/ORI/SR/ST/SBR | `kind:"sbn"`; `balance` = modal + total keuntungan (current value); `invested` = Total Modal Investasi; `face` = units × 1.000.000 (nominal); `return_pct` = **Kupon / Tahun** (NOT yield); `payout` = 6 for FR/PBS, 1 for ORI/SR/ST/SBR; `maturity` = Jatuh Tempo as YYYY-MM-DD |
| Corporate bond | `kind:"bond"`, same fields; `payout` from the coupon schedule, 0 if no coupon |
| Mutual fund | `kind:"mutual_fund"`; `balance` = nilai sekarang; `invested` = modal; `return_pct` only if the user gives an expected return |
| Gold (Pegadaian, Antam, Bibit Emas…) | `kind:"gold"`, `currency:"XAU"`; `balance` = **grams** (Kantong prices it daily); `invested` = modal in **IDR** |
| Crypto (Pintu, Indodax, Tokocrypto…) | `kind:"crypto"`, `currency` = the coin symbol, never its name (Bitcoin→BTC, Ethereum→ETH, Solana→SOL, Cardano→ADA, Dogecoin→DOGE); `balance` = **coins** (Kantong prices it from Indodax); `invested` = modal in **IDR**. A buy is a transaction, not a balance edit: transfer from the bank to this asset with `to_currency` = the coin and `to_amount` = coins (omit `to_amount` when unknown: Kantong takes the price at that time) |
| Stock (total) | `kind:"stock"`; `balance`, `invested` |
| Bank / e-wallet | `balance`; for bank `return_pct` = bunga % per tahun if shown |
| Credit card / paylater / loan | `kind:"credit_card"`, `"paylater"` or `"loan"`; `balance` = amount still owed as a **negative** number (tagihan Rp2.350.000 → `-2350000`); no `invested`; `due_day` = tanggal jatuh tempo (1–31) if shown |

## Pitfalls
- Bond `balance` needs **Total Keuntungan** from the "Detail Portofolio" page (can be negative). The summary card only shows Kupon Berjalan / Kupon Harian, which are NOT the profit: using them gives a wrong balance. Only the card sent → ask for the Detail screenshot, or propose balance = modal and say so.
- Compare the computed balance with the listed asset before proposing; if identical, report "no change" and write nothing.
- Coupons already received (cash in the bank) and Kupon Penjual are not added to `balance`.
- Coupon rate / maturity not on the screenshot: look them up (KSEI or BCA series page), not the yield shown in the app. Monthly-coupon SBN (SR/ORI/ST) → `payout:1`; unknown unit count → say `face` is assumed.
- Cash moves (e.g. friend swaps balance for cash) change the `Cash`/bank asset balances; check the asset list after any such correction.
- A user message like "Update asset X" with a screenshot is a request to propose, not to write: show the values and wait for "ok" (step 3) even when the numbers look obvious.

Skip anything you cannot read clearly and say which field was unclear. Never store account numbers.
