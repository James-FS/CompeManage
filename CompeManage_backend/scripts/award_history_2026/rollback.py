"""Restore the history repair only if no affected records have changed since that run."""
import json

from repair import ORIGINAL, apply_rows, connect, digest, invalidate, options, require, snapshot


def rollback(args):
    receipt = json.loads(args.receipt.read_text(encoding="utf-8"))
    with connect(args) as db, db.cursor() as cur:
        cur.execute("SELECT @@server_uuid AS server, DATABASE() AS db")
        instance = cur.fetchone()
        require(all(receipt["instance"][k] == v for k, v in instance.items()),
                "Receipt belongs to another server or database")
        require(digest(snapshot(cur)) == receipt["after"], "Records changed since repair or receipt is stale")
        apply_rows(cur, receipt["undo"])
        require(digest(snapshot(cur)) == ORIGINAL, "Rollback verification failed")
        invalidate(cur)
        db.commit()
    print("Rolled back: original awards, memberships, advisors and change history verified.")


if __name__ == "__main__":
    rollback(options(__doc__))
