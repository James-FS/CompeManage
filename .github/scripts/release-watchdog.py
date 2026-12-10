"""Start a missing develop-to-main release from an independent timer."""

import json
import os
import sys
from datetime import UTC, datetime, time, timedelta
from pathlib import Path
from urllib.parse import urlencode
from urllib.request import Request, urlopen
from zoneinfo import ZoneInfo


HONG_KONG = ZoneInfo("Asia/Hong_Kong")
RELEASE_TIMES = (time(0, 17), time(12, 17), time(18, 17))
GRACE_PERIOD = timedelta(minutes=15)
WORKFLOW = "/actions/workflows/branch-automation.yml"
DEFERRED_STEP = "Release deferred because branch tips changed"


class GitHub:
    def __init__(self, repository, token):
        self.base_url = f"https://api.github.com/repos/{repository}"
        self.headers = {
            "Accept": "application/vnd.github+json",
            "Authorization": f"Bearer {token}",
            "X-GitHub-Api-Version": "2026-03-10",
        }

    def request(self, path, data=None):
        request = Request(
            self.base_url + path,
            data=json.dumps(data).encode() if data is not None else None,
            headers={**self.headers, "Content-Type": "application/json"},
        )
        with urlopen(request, timeout=30) as response:
            return json.load(response)

    def items(self, path, key, **params):
        page = 1
        while True:
            query = urlencode({**params, "per_page": 100, "page": page})
            items = self.request(f"{path}?{query}")[key]
            yield from items
            if len(items) < 100:
                return
            page += 1


def current_slot(now):
    local_now = now.astimezone(HONG_KONG)
    if local_now.weekday() < 5:
        for release_time in reversed(RELEASE_TIMES):
            slot = datetime.combine(local_now.date(), release_time, HONG_KONG)
            if local_now >= slot:
                return slot if local_now >= slot + GRACE_PERIOD else None
    return None


def release_deferred(github, run):
    for job in github.items(f"/actions/runs/{run['id']}/jobs", "jobs"):
        if job["name"] == "promote":
            return any(
                step["name"] == DEFERRED_STEP and step["conclusion"] == "success"
                for step in job["steps"]
            )
    return False


def check_release(github, now):
    slot = current_slot(now)
    if slot is None:
        return
    label = slot.strftime("%H:%M")
    title = f"Release {label}"
    since = (slot - timedelta(days=1)).astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
    releases = [
        run for run in github.items(f"{WORKFLOW}/runs", "workflow_runs", branch="main", created=f">={since}")
        if run["display_title"].startswith("Release ")
    ]
    for run in releases:
        if run["status"] != "completed":
            print(f"{slot.isoformat()}: release {run['id']} is {run['status']}.")
            return
    for run in releases:
        if run["display_title"] != title or datetime.fromisoformat(run["created_at"]) < slot:
            continue
        conclusion = run["conclusion"]
        if conclusion == "cancelled" or (conclusion == "success" and release_deferred(github, run)):
            continue
        print(f"{slot.isoformat()}: release {run['id']} finished with {conclusion}.")
        return

    comparison = github.request("/compare/main...develop")["status"]
    if comparison != "ahead":
        print(f"{slot.isoformat()}: develop is {comparison} relative to main.")
        return
    run = github.request(f"{WORKFLOW}/dispatches", {
        "ref": "main",
        "inputs": {"mode": "release", "slot": label},
    })
    print(f"{slot.isoformat()}: dispatched release {run['workflow_run_id']}.")


if __name__ == "__main__":
    token = (Path(os.environ["CREDENTIALS_DIRECTORY"]) / "github-token").read_text().strip()
    check_release(GitHub(sys.argv[1], token), datetime.now(UTC))
