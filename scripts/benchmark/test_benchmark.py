#!/usr/bin/env python3
"""Unit tests for the pure helpers in benchmark.py (stdlib unittest).

Run: python3 -m unittest test_benchmark -v  (in this directory)
"""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import benchmark  # noqa: E402


class TestFormat(unittest.TestCase):
    def test_fmt_time(self):
        self.assertEqual(benchmark.fmt_time(0.4), "400 ms")
        self.assertEqual(benchmark.fmt_time(1.5), "1.50 s")

    def test_fmt_mb(self):
        self.assertEqual(benchmark.fmt_mb(67.5 * 1024 * 1024), "67.5 MB")


class TestSummarize(unittest.TestCase):
    def test_median_of_runs(self):
        m = {"times": [0.3, 0.9, 0.6], "peak_rss": [100, 300, 200], "errors": []}
        s = benchmark.summarize(m)
        self.assertEqual(s["time"], 0.6)
        self.assertEqual(s["rss"], 200)

    def test_failed_measurement(self):
        self.assertIsNone(benchmark.summarize(None))
        self.assertIsNone(benchmark.summarize(
            {"times": [], "peak_rss": [], "errors": ["boom"]}))

    def test_ratio(self):
        a = {"time": 1.0, "rss": 100}
        b = {"time": 2.0, "rss": 300}
        self.assertIn("2.0x time", benchmark.ratio(b, a))
        self.assertIn("3.0x memory", benchmark.ratio(b, a))
        self.assertEqual(benchmark.ratio(None, a), "n/a")


class TestTreeMemory(unittest.TestCase):
    @unittest.skipUnless(os.path.isdir("/proc/self"), "Linux only")
    def test_own_process_is_measured(self):
        self.assertGreater(benchmark.tree_rss(os.getpid()), 0)

    @unittest.skipUnless(os.path.isdir("/proc/self"), "Linux only")
    def test_pss_of_self(self):
        pss = benchmark._pss_bytes(os.getpid())
        self.assertIsNotNone(pss)
        self.assertGreater(pss, 0)


class TestFixtures(unittest.TestCase):
    def test_fixtures_exist_and_are_local(self):
        names = sorted(os.listdir(benchmark.FIXTURES))
        self.assertEqual(names, ["01-simple.html", "02-text.html",
                                 "03-table.html", "04-js.html"])
        for name in names:
            text = open(os.path.join(benchmark.FIXTURES, name)).read()
            self.assertNotIn("http://", text, name)
            self.assertNotIn("https://", text, name)


if __name__ == "__main__":
    unittest.main()
