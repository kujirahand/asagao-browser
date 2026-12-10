import json
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import layout_diff as ld  # noqa: E402


class NormalizeTagTest(unittest.TestCase):
    def test_lowercase_to_canonical(self):
        for low, want in [
            ("animatemotion", "animateMotion"),
            ("clippath", "clipPath"),
            ("lineargradient", "linearGradient"),
            ("feblend", "feBlend"),
            ("foreignobject", "foreignObject"),
            ("textpath", "textPath"),
        ]:
            self.assertEqual(ld.normalize_tag(low), want)

    def test_canonical_stays(self):
        self.assertEqual(ld.normalize_tag("animateMotion"), "animateMotion")

    def test_other_tags_untouched(self):
        for t in ("div", "span", "myWidget"):
            self.assertEqual(ld.normalize_tag(t), t)


class NormalizePathTest(unittest.TestCase):
    def test_asagao_path(self):
        self.assertEqual(
            ld.normalize_path("html/body/svg[1]/clippath[1]"),
            "html/body/svg[1]/clipPath[1]",
        )

    def test_bare_and_unknown_segments(self):
        self.assertEqual(ld.normalize_path("html/body/myWidget[2]"), "html/body/myWidget[2]")


class ChromeKeyTest(unittest.TestCase):
    def test_svg_key(self):
        box = {"path": "html[0]/body[0]/svg[0]/animatemotion[0]"}
        self.assertEqual(ld.chrome_key(box), "html/body/svg[1]/animateMotion[1]")


class LoadTest(unittest.TestCase):
    def _write(self, d, name, obj):
        p = os.path.join(d, name)
        with open(p, "w") as f:
            json.dump(obj, f)
        return p

    def test_common_set_and_missing(self):
        with tempfile.TemporaryDirectory() as d:
            chrome = self._write(d, "c.json", {"boxes": [
                {"path": "html[0]/body[0]/svg[0]/clippath[0]", "tag": "clippath",
                 "x": 1, "y": 2, "w": 3, "h": 4},
                {"path": "html[0]/body[0]/svg[0]/lineargradient[0]", "tag": "lineargradient",
                 "x": 1, "y": 2, "w": 3, "h": 4},
            ]})
            asagao = self._write(d, "a.json", {"matches": [
                {"path": "/html/body/svg[1]/clipPath[1]", "tag": "clipPath",
                 "box": {"x": 0.75, "y": 1.5, "width": 2.25, "height": 3}},
            ]})
            c = ld.load_chrome(chrome)
            all_paths, boxed = ld.load_asagao(asagao)
            clip = "html/body/svg[1]/clipPath[1]"
            grad = "html/body/svg[1]/linearGradient[1]"
            self.assertIn(clip, set(c) & all_paths)
            self.assertIn(clip, boxed)
            self.assertEqual(c[clip]["tag"], "clipPath")
            self.assertEqual(boxed[clip]["tag"], "clipPath")
            self.assertEqual(set(c) - all_paths, {grad})
            self.assertEqual(all_paths - set(c), set())


if __name__ == "__main__":
    unittest.main()
