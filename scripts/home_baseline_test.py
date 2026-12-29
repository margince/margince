import os
import subprocess
import tempfile
from pathlib import Path
import unittest
from unittest.mock import patch

import home_baseline as baseline


def snapshot():
    baseline.git("add", ".")
    baseline.git("-c", "user.name=Test", "-c", "user.email=test@example.test",
                 "commit", "-qm", "fixture")
    return baseline.commit("HEAD")


class HomeBaseline(unittest.TestCase):
    def setUp(self):
        repo = tempfile.TemporaryDirectory()
        self.addCleanup(repo.cleanup)
        self.addCleanup(os.chdir, os.getcwd())
        os.chdir(repo.name)
        environment = patch.dict(os.environ)
        environment.start()
        self.addCleanup(environment.stop)
        for key in [name for name in os.environ if name.startswith("GIT_")]:
            del os.environ[key]
        os.environ.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
        baseline.git("init", "-q")
        files = set(baseline.REVIEW)
        tracked = patch.object(baseline, "FILES", files)
        tracked.start()
        self.addCleanup(tracked.stop)
        for path in files | {root + "source.go" for root in baseline.ROOTS} | {
            baseline.BRIEF + "brief.tsx", baseline.ATTENTION + "worklist.go",
            baseline.ATTENTION + "kinds_gen.go", baseline.ATTENTION + "homedealsparts_test.go",
        }:
            source = Path(path)
            source.parent.mkdir(parents=True, exist_ok=True)
            source.write_text("source\n\n")
        self.base = snapshot()

    def test_every_tracked_file_in_the_basket_is_counted_once(self):
        revision = self.base
        paths = subprocess.check_output(
            ["git", "ls-tree", "-r", "--name-only", revision, "--", *baseline.ROOTS],
            text=True,
        ).splitlines()
        rows = list(baseline.inventory(revision))
        self.assertCountEqual([row[4] for row in rows], paths + sorted(baseline.FILES))
        self.assertTrue(all(row[-1] <= row[-2] for row in rows))
        scopes = {row[4]: row[1] for row in rows}
        for path in baseline.REVIEW:
            self.assertEqual(scopes[path], "A+B")
        self.assertEqual(scopes[baseline.BRIEF + "brief.tsx"], "A+B")
        self.assertEqual(scopes[baseline.ATTENTION + "worklist.go"], "B")
        self.assertEqual(scopes[baseline.ATTENTION + "kinds_gen.go"], "generated")
        self.assertEqual(scopes[baseline.ATTENTION + "homedealsparts_test.go"], "tests")

    def test_moving_review_code_outside_the_original_folders_saves_nothing(self):
        Path(sorted(baseline.REVIEW)[0]).rename("engine.go")
        rows = list(baseline.inventory(self.base, snapshot()))
        changed = [row for row in rows if row[-4:-2] != row[-2:]]
        self.assertEqual({row[1] for row in changed}, {"A+B"})
        self.assertCountEqual([row[-4:] for row in changed], [(2, 1, 0, 0), (0, 0, 2, 1)])

    def test_a_missing_shared_reader_cannot_shrink_the_denominator(self):
        baseline.FILES.add("backend/missing-reader.go")
        with self.assertRaisesRegex(ValueError, "missing-reader"):
            list(baseline.inventory(self.base))


if __name__ == "__main__":
    unittest.main()
