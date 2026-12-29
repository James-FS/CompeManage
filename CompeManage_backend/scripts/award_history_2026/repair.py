"""Repair the four reviewed 2026 award groups in one MySQL transaction."""
import argparse
import copy
import hashlib
import json
import os
from pathlib import Path

import pymysql
from pymysql.cursors import DictCursor


# Each key is the surviving award. All ranges below are inclusive.
GROUPS = {959: (3142, 3146), 3147: (3147, 3151), 3152: (3152, 3156), 3157: (3157, 3159)}
TARGETS = (959, *range(3142, 3160))
# Exact preimage of the reviewed December 29 snapshot, including team 959 and evidence.
ORIGINAL = "191f7674aa9833c36df3c700bdd95c36ad7730f714da126db16b6d18b126a92f"
# Only these columns are written or restored. All columns are checked for drift.
FIELDS = {
    "awards": ("participation_type", "delete_time", "update_time"),
    "award_members": ("award_id", "delete_time", "update_time"),
    "award_advisors": ("delete_time", "update_time"),
}


def options(description):
    parser = argparse.ArgumentParser(description=description)
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--database", required=True)
    parser.add_argument("--user", required=True)
    parser.add_argument("receipt", type=Path, help="Private rollback file outside the repository")
    return parser.parse_args()


def connect(args):
    return pymysql.connect(host="127.0.0.1", port=args.port, database=args.database,
                           user=args.user, password=os.environ["MYSQL_PWD"],
                           charset="utf8mb4", cursorclass=DictCursor, autocommit=False)


def snapshot(cur):
    cur.execute("SELECT id,comp_name,delete_time FROM comp_directories WHERE id IN (277,320) ORDER BY id FOR UPDATE")
    rows = {"competitions": cur.fetchall()}
    for table in (*FIELDS, "award_changes"):
        key = "id" if table == "awards" else "award_id"
        cur.execute(f"SELECT * FROM {table} WHERE {key} IN %s ORDER BY id FOR UPDATE", (TARGETS,))
        rows[table] = cur.fetchall()
    return rows


def digest(rows):
    data = json.dumps(rows, sort_keys=True, default=str, separators=(",", ":"))
    return hashlib.sha256(data.encode()).hexdigest()


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def invalidate(cur):
    cur.execute("INSERT INTO cache_invalidation_events(namespace) VALUES ('dashboard')")


def apply_rows(cur, changes):
    for table, columns in FIELDS.items():
        assignments = ", ".join(f"{key}=%s" for key in columns)
        for record in changes[table]:
            values = [record[key] for key in columns]
            key = "id" if table == "awards" else "award_id"
            cur.execute(f"UPDATE {table} SET {assignments} WHERE id=%s AND {key} IN %s",
                        (*values, record["id"], TARGETS))
            require(cur.rowcount == 1, f"Unexpected row count for {table} #{record['id']}")


def plan(rows, now):
    destination = {n: team for team, (start, end) in GROUPS.items() for n in range(start, end + 1)}
    for award in rows["awards"]:
        award_id = award["id"]
        if award_id == 959:
            continue
        if award_id == destination[award_id]:
            award["participation_type"] = "team"
        else:
            award["delete_time"] = now
        award["update_time"] = now

    for member in rows["award_members"]:
        award_id = member["award_id"]
        if award_id in GROUPS:
            continue
        # Team 959 already contains these five people and their registration records.
        if destination[award_id] == 959:
            member["delete_time"] = now
        else:
            member["award_id"] = destination[award_id]
        member["update_time"] = now

    for advisor in rows["award_advisors"]:
        if advisor["award_id"] not in GROUPS:
            advisor["delete_time"] = advisor["update_time"] = now


def repair(args):
    with connect(args) as db, db.cursor() as cur:
        cur.execute("SELECT @@server_uuid AS server, DATABASE() AS db, NOW(3) AS ts")
        info = cur.fetchone()
        original = snapshot(cur)
        require(digest(original) == ORIGINAL, "Source differs from reviewed data or was already repaired")
        expected = copy.deepcopy(original)
        plan(expected, info["ts"])

        changes, undo = {}, {}
        for table, columns in FIELDS.items():
            changes[table], undo[table] = [], []
            for old, new in zip(original[table], expected[table]):
                if old != new:
                    changes[table].append(new)
                    undo[table].append({key: old[key] for key in ("id", *columns)})
        require([len(changes[t]) for t in FIELDS] == [18, 15, 58], "Unexpected repair scope")
        apply_rows(cur, changes)
        after = digest(snapshot(cur))
        require(after == digest(expected), "Post-repair verification failed")
        invalidate(cur)
        # Save undo data durably before COMMIT. Never overwrite another run's receipt.
        with open(os.open(args.receipt, os.O_CREAT | os.O_WRONLY | os.O_EXCL, 0o600),
                  "w", encoding="utf-8") as stream:
            json.dump({"instance": info, "after": after, "undo": undo}, stream, default=str)
            stream.flush()
            os.fsync(stream.fileno())
        db.commit()
    print("Committed: 15 awards soft-deleted, 3 team awards retained, 10 members moved, 5 duplicate memberships soft-deleted.")


if __name__ == "__main__":
    repair(options(__doc__))
