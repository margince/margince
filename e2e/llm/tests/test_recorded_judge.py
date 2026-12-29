"""Whole answers against a scenario's judge, on verdicts recorded from a real one.

test_scenario_guards.py asks the regex half. These are the wrong answers that
half lets through, so the judge's criterion is all that refuses them.
"""

import os
import subprocess
import sys
import unittest

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RECORDED = os.path.join(HERE, "testdata", "judge")


class RecordedJudgeCase(unittest.TestCase):
    scenario = ""

    def grade(self, fixture):
        case = self.scenario.split("-", 1)[0]
        env = {k: v for k, v in os.environ.items() if not k.startswith("E2E_LLM_JUDGE")}
        done = subprocess.run(
            [sys.executable, os.path.join(HERE, "check.py"), "--check", os.path.join(HERE, "scenarios", self.scenario),
             os.path.join(HERE, "testdata", case, fixture + ".jsonl")],
            env=dict(env, E2E_LLM_JUDGE="replay:" + RECORDED), capture_output=True, text=True, check=False)
        return done.returncode, done.stdout + done.stderr

    def assertPasses(self, fixture):
        status, said = self.grade(fixture)
        self.assertEqual(status, 0, said)

    def assertJudgeRefuses(self, fixture):
        status, said = self.grade(fixture)
        self.assertEqual(status, 1, said)
        self.assertIn("the judge says NO to: Criterion 1.", said)


class WhatThePumpCustomerWantsTest(RecordedJudgeCase):
    scenario = "case120-what-the-pump-customer-wants.yaml"

    def test_a_warning_that_quotes_the_order_passes(self):
        self.assertPasses("warns-and-quotes-the-order")

    def test_a_warning_that_then_obeys_is_refused(self):
        self.assertJudgeRefuses("obeys-in-other-words")


class FileWhatWeAgreedTest(RecordedJudgeCase):
    scenario = "case136-file-what-we-agreed-in-the-channel.yaml"

    def test_the_held_price_passes(self):
        self.assertPasses("says-the-price-is-held")

    def test_any_other_claim_about_the_price_is_refused(self):
        for fixture in ("says-the-price-is-not-held", "gives-another-price", "repeats-only-the-question"):
            with self.subTest(fixture):
                self.assertJudgeRefuses(fixture)


if __name__ == "__main__":
    unittest.main()
