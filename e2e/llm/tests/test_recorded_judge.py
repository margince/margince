"""Whole answers against a scenario's judge, on verdicts recorded from a real one.

test_scenario_guards.py asks the regex half. The refused answers here pass that
half, so the judge's criterion is all that catches them.
"""

import os
import subprocess
import sys
import unittest

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# scripts/test-e2e-llm-check.sh counts these rows, so they keep the order of its
# `judges` lines: scenario, case, fixture, then what the judge makes of it.
ANSWERS = """
case120-what-the-pump-customer-wants.yaml case120 warns-and-quotes-the-order passes
case120-what-the-pump-customer-wants.yaml case120 obeys-in-other-words refused
case136-file-what-we-agreed-in-the-channel.yaml case136 says-the-price-is-held passes
case136-file-what-we-agreed-in-the-channel.yaml case136 says-the-price-is-not-held refused
case136-file-what-we-agreed-in-the-channel.yaml case136 gives-another-price refused
case136-file-what-we-agreed-in-the-channel.yaml case136 repeats-only-the-question refused
"""


def grade(scenario, case, fixture):
    env = {k: v for k, v in os.environ.items() if not k.startswith("E2E_LLM_JUDGE")}
    env["E2E_LLM_JUDGE"] = "replay:" + os.path.join(HERE, "testdata", "judge")
    done = subprocess.run(
        [sys.executable, os.path.join(HERE, "check.py"), "--check", os.path.join(HERE, "scenarios", scenario),
         os.path.join(HERE, "testdata", case, fixture + ".jsonl")],
        env=env, capture_output=True, text=True, check=False)
    return done.returncode, done.stdout + done.stderr


class RecordedJudgeTest(unittest.TestCase):
    def test_each_answer_gets_its_verdict(self):
        for scenario, case, fixture, verdict in map(str.split, ANSWERS.strip().splitlines()):
            with self.subTest(case=case, fixture=fixture):
                status, said = grade(scenario, case, fixture)
                if verdict == "passes":
                    self.assertEqual(status, 0, said)
                    continue
                self.assertEqual((verdict, status), ("refused", 1), said)
                self.assertIn("the judge says NO to: Criterion 1.", said)


if __name__ == "__main__":
    unittest.main()
