"""Tests of what scripts/weekly-check.py decides, without the network."""
import datetime
import importlib.util
import pathlib
import unittest

path = pathlib.Path(__file__).with_name("weekly-check.py")
spec = importlib.util.spec_from_file_location("weekly_check", path)
weekly = importlib.util.module_from_spec(spec)
spec.loader.exec_module(weekly)


def match(id, severity, type="apk", epss=0.001, attacked=False):
    return {
        "vulnerability": {"id": id, "severity": severity, "epss": [{"epss": epss}], "knownExploited": [{}] if attacked else [], "fix": {"versions": []}},
        "artifact": {"name": "x", "version": "1", "type": type},
    }


class Weekly(unittest.TestCase):
    def test_newer(self):
        plain = weekly.PLAIN
        self.assertEqual(weekly.newer("0.9.0", ["0.9.0", "0.10.0", "latest", "0.11.0-rc1"], plain), "0.10.0")
        self.assertIsNone(weekly.newer("0.10.0", ["0.9.9", "0.10.0"], plain))
        self.assertIsNone(weekly.newer("v3.7.23", ["v3.7.23", "v3.8.3", "3.7.24"], weekly.TAGS["traefik"]))
        self.assertIsNone(weekly.newer("17.12-alpine", ["17.12-alpine", "18.3-alpine", "17.13"], weekly.TAGS["postgres"]))

    def test_an_answer_without_versions_is_no_good_news(self):
        for current, tags in [("0.1.0", ["latest"]), ("latest", ["0.1.0"])]:
            with self.assertRaises(ValueError):
                weekly.newer(current, tags, weekly.PLAIN)

    def test_known_until_the_date(self):
        known = weekly.parse_known("# comment\n\nrelay CVE-1 2027-02-15 not used here\n")
        same, other = ("relay", "CVE-1", ""), ("postgres", "CVE-1", "")
        self.assertEqual(weekly.split_known([same, other], known, datetime.date(2027, 2, 15)), ([other], [same]))
        self.assertEqual(weekly.split_known([same], known, datetime.date(2027, 2, 16)), ([same], []))

    def test_known_needs_a_reason(self):
        with self.assertRaises(ValueError):
            weekly.parse_known("relay CVE-1 2027-02-15")

    def test_judge(self):
        look, rest = weekly.judge({"matches": [
            match("base", "High"),
            match("base", "High"),
            match("medium", "Medium", attacked=True),
            match("critical", "Critical"),
            match("program", "High", type="go-module"),
            match("likely", "High", epss=0.2),
            match("attacked", "High", attacked=True),
        ]})
        self.assertEqual(sorted(look), ["attacked", "critical", "likely", "program"])
        self.assertIn("ATTACKS", look["attacked"])
        self.assertEqual(rest, 1)

    def test_the_list_in_the_repository(self):
        weekly.parse_known(path.with_name("weekly-known.txt").read_text())


if __name__ == "__main__":
    unittest.main()
