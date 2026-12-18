#!/usr/bin/env python3
"""kantong-recap: read a day's spending recap from the Kantong API (never the database).

  recap.py [today|yesterday|YYYY-MM-DD]        print the recap and rule-based tips
  recap.py send [today|yesterday|YYYY-MM-DD]   have Kantong send it to the account's Telegram now
Uses FINANCE_API_URL / FINANCE_API_TOKEN from this Hermes profile's .env.
"""
import json, os, sys, urllib.error, urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path

WIB = timezone(timedelta(hours=7))


def env():
    e = dict(os.environ)
    here = Path(__file__).resolve()
    p = (here.parents[3] if here.parents[2].name == "skills" else Path.home() / ".hermes") / ".env"
    if p.exists():
        for line in p.read_text().splitlines():
            if "=" in line and not line.lstrip().startswith("#"):
                k, v = line.split("=", 1)
                e[k.strip()] = v.strip().strip("\"'")
    return e


def api(e, method, path):
    req = urllib.request.Request(e["FINANCE_API_URL"].rstrip("/") + path, method=method,
                                 headers={"Authorization": "Bearer " + e["FINANCE_API_TOKEN"]})
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            return r.status, json.loads(r.read() or b"null")
    except urllib.error.HTTPError as err:
        body = err.read().decode("utf-8", "replace")
        try:
            body = json.loads(body).get("error", body)
        except ValueError:
            pass
        return err.code, body


def day(arg):
    now = datetime.now(WIB).date()
    if arg in (None, "today", "hari-ini"):
        return now.isoformat()
    if arg in ("yesterday", "kemarin"):
        return (now - timedelta(days=1)).isoformat()
    try:
        return datetime.strptime(arg, "%Y-%m-%d").date().isoformat()
    except ValueError:
        sys.exit("✗ tanggal harus today, yesterday, atau YYYY-MM-DD")


def main(argv):
    e = env()
    send = bool(argv) and argv[0] == "send"
    if send:
        argv = argv[1:]
    date = day(argv[0] if argv else None)
    if send:
        st, body = api(e, "POST", "/api/recap/send?date=" + date)
        if st != 202:
            sys.exit(f"✗ {st} {body}")
        print(f"✓ rekap {date} sedang dikirim ke Telegram")
        return
    st, body = api(e, "GET", "/api/recap?date=" + date)
    if st != 200:
        sys.exit(f"✗ {st} {body}")
    print(body["text"].rstrip())
    if body["tips"]:
        print("\nSaran (aturan):")
        for t in body["tips"]:
            print("- " + t)


if __name__ == "__main__":
    main(sys.argv[1:])
