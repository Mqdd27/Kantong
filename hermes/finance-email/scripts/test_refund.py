"""python3 -I test_refund.py: refund emails are detected; post.py turns a model's out/Makan into in/Refund."""
import io, json, sys, tempfile
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parent))
import common, post

body = ("Dear x,\nYour refund of Rp9.000 is successful. Transaction amount has been returned back to your account.\n"
        "Refund from: Shopee - x\nRefund Amount:Rp9.000\n")
assert common.is_refund("Successful Refund", body)
assert common.is_refund("Transaksi", "Dana telah dikembalikan ke rekening Anda")
assert not common.is_refund("Successful Payment", "Paid to Shopee. Read our refund policy at seabank.co.id")

d = Path(tempfile.mkdtemp())
common.STATE_DIR, common.PENDING, common.REFUNDS, common.SKIPPED, common.LOG = d, d / "p.json", d / "r.json", d / "s.json", d / "l"
post.REFUNDS, post.SKIPPED = common.REFUNDS, common.SKIPPED
common.remember_fetched(["<r>", "<o>"]); common.remember_refunds(["<r>"])
sent = []
post.api = lambda env, m, path, body=None: (sent.append(body), (201, {}))[1]
post.load_env = lambda: {}
tx = {"occurred_at": "2026-12-14T19:16:00+07:00", "amount": 9000, "type": "out", "category": "Makan", "merchant": "Shopee"}
sys.stdin = io.StringIO(json.dumps({"transactions": [dict(tx, source_ref="<r>"), dict(tx, source_ref="<o>")]}))
sys.stdout = io.StringIO(); post.main(); sys.stdout = sys.__stdout__
assert [(t["type"], t["category"]) for t in sent] == [("in", "Refund"), ("out", "Makan")], sent
print("ok")
