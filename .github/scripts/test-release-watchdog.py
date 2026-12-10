import runpy
import unittest
from contextlib import redirect_stdout
from datetime import datetime
from io import StringIO
from pathlib import Path
from unittest.mock import Mock, call


script = runpy.run_path(Path(__file__).with_name("release-watchdog.py"))
check_release = script["check_release"]
current_slot = script["current_slot"]
workflow = script["WORKFLOW"]
deferred_step = script["DEFERRED_STEP"]


class ReleaseWatchdogTest(unittest.TestCase):
    def check(self, github, timestamp="2026-12-10T12:32:00+08:00"):
        with redirect_stdout(StringIO()):
            check_release(github, datetime.fromisoformat(timestamp))

    def github(self, runs=(), comparison="ahead", jobs=()):
        github = Mock()
        github.items.side_effect = lambda path, key, **params: runs if key == "workflow_runs" else jobs
        github.request.side_effect = lambda path, data=None: {"status": comparison} if data is None else {"workflow_run_id": 42}
        return github

    def run_record(self, status="completed", conclusion="success", title="Release 12:17"):
        return {
            "id": 1,
            "display_title": title,
            "created_at": "2026-12-10T04:17:00Z",
            "status": status,
            "conclusion": conclusion,
        }

    def assert_dispatched(self, github, slot="12:17"):
        self.assertIn(
            call(f"{workflow}/dispatches", {"ref": "main", "inputs": {"mode": "release", "slot": slot}}),
            github.request.call_args_list,
        )

    def test_weekday_schedule_and_grace_period(self):
        for timestamp, result in (
            ("2026-12-13T16:32:00Z", "00:17"),
            ("2026-12-10T12:31:59+08:00", None),
            ("2026-12-10T12:32:00+08:00", "12:17"),
            ("2026-12-10T18:32:00+08:00", "18:17"),
            ("2026-12-11T16:32:00Z", None),
        ):
            with self.subTest(timestamp=timestamp):
                slot = current_slot(datetime.fromisoformat(timestamp))
                self.assertEqual(result, slot.strftime("%H:%M") if slot else None)

    def test_missing_run_dispatches_after_grace_period(self):
        github = self.github([self.run_record(title="Integrate develop modules")])
        self.check(github, "2026-12-10T12:31:00+08:00")
        github.items.assert_not_called()
        self.check(github)
        self.assert_dispatched(github)

    def test_queued_or_running_release_blocks_duplicate_dispatch(self):
        for status in ("queued", "in_progress", "waiting"):
            github = self.github([self.run_record(status=status, title="Release manual")])
            self.check(github)
            github.request.assert_not_called()

    def test_current_or_diverged_branches_skip_dispatch(self):
        for comparison in ("identical", "behind", "diverged"):
            github = self.github(comparison=comparison)
            self.check(github)
            github.request.assert_called_once_with("/compare/main...develop")

    def test_completed_slot_and_ci_failure_stop_dispatch(self):
        for conclusion in ("success", "failure"):
            github = self.github([self.run_record(conclusion=conclusion)])
            self.check(github)
            github.request.assert_not_called()

    def test_deferred_or_cancelled_run_can_be_dispatched_again(self):
        jobs = [{"name": "promote", "steps": [{"name": deferred_step, "conclusion": "success"}]}]
        for conclusion in ("success", "cancelled"):
            github = self.github([self.run_record(conclusion=conclusion)], jobs=jobs)
            self.check(github)
            self.assert_dispatched(github)


if __name__ == "__main__":
    unittest.main()
