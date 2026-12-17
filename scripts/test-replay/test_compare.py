"""Small checks of the comparison rules. Run with unittest discovery."""

import csv
from pathlib import Path
import tempfile
import unittest

import compare


class ReplayTests(unittest.TestCase):
    def setUp(self):
        self.selector = compare.planner("unused")

    def test_test_import_stops_at_its_binary(self):
        edges = {"feature": {"consumer.test"}, "consumer": {"app.test"}}
        binaries = {"consumer.test": "consumer", "app.test": "app"}
        reached = list(self.selector.reached(edges, "feature", binaries))
        self.assertEqual(reached, [("consumer.test", ("feature", "consumer.test"))])

    def test_single_feature_count_uses_shortest_path(self):
        prefix = "backend/internal/modules/contacts"
        suite = "backend/internal/compose/integration/searchtext"
        edges = {
            "contacts": {"middle"},
            "middle": {"search.test"},
            "sub": {"search.test"},
        }
        dirs = {
            "contacts": prefix,
            "sub": prefix + "/sub",
            "middle": "middle",
            "search": suite,
        }
        self.selector.go_graph = lambda tagged: (
            edges,
            {"search.test": "search"},
            dirs,
            {},
        )
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work)
            compare.module_paths(self.selector, folder)
            with (folder / "module-paths.csv").open() as stream:
                rows = list(csv.DictReader(stream))
        self.assertEqual(
            rows,
            [dict(suite=suite, feature="contacts", path=prefix + "/sub -> " + suite)],
        )

    def test_full_fallback_includes_every_database_test(self):
        import io

        row = compare.row(
            self.selector,
            "probe",
            "Makefile",
            ["Makefile"],
            "standard",
            {"pkg": 4.2},
            {"pkg": 3},
            io.StringIO(),
        )
        self.assertEqual(row["local"], "full")
        self.assertGreater(row["seconds"], compare.REFERENCE["full"])
        self.assertEqual(row["db_tests"], 3)
        self.assertEqual(row["db_percent"], 100)

    def test_unknown_unit_package_has_a_cost(self):
        plan = self.selector.Plan(False)
        plan.add("Go unit", "backend/new", "backend/new/new.go", ["backend/new"])
        seconds, missing, _ = compare.local_estimate(plan, "standard", "new")
        self.assertEqual(missing, 1)
        self.assertGreater(seconds, 1.43)
