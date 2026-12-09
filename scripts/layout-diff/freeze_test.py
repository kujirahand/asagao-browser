import contextlib
import io
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import freeze  # noqa: E402

CSS_JA = "/* 日本語のコメント。文字コードの判定を確認する */\nbody { color: red; }\n"
HTML_SHELL = ('<!DOCTYPE html><html><head><script src="/app.js"></script>'
              '</head><body><main id="app"></main></body></html>')


class DecodeTextTest(unittest.TestCase):
    def test_utf8(self):
        self.assertEqual(freeze.decode_text(CSS_JA.encode("utf-8")), CSS_JA)

    def test_shift_jis(self):
        self.assertEqual(freeze.decode_text(CSS_JA.encode("shift_jis")), CSS_JA)

    def test_euc_jp(self):
        text = "/* 日本語の文字コードを判定する。漢字を沢山書く。*/\na { color: blue; }\n"
        self.assertEqual(freeze.decode_text(text.encode("euc_jp")), text)

    def test_charset_declaration(self):
        text = '@charset "Shift_JIS";\n' + CSS_JA
        self.assertEqual(freeze.decode_text(text.encode("shift_jis")), text)

    def test_invalid_does_not_raise(self):
        out = freeze.decode_text(b"\xff\xfe\x00\x80 css \x81")
        self.assertIsInstance(out, str)

    def test_invalid_without_bom_has_replacement(self):
        out = freeze.decode_text(b"body{}\xff\xff\xff")
        self.assertIsInstance(out, str)
        self.assertIn("�", out)

    def test_utf8_bom(self):
        out = freeze.decode_text(b"\xef\xbb\xbf" + CSS_JA.encode("utf-8"))
        self.assertEqual(out, CSS_JA)


class LooksLikeHTMLTest(unittest.TestCase):
    def test_full_document(self):
        self.assertTrue(freeze.looks_like_html(HTML_SHELL))

    def test_doctype(self):
        self.assertTrue(freeze.looks_like_html("  \n<!doctype html>\n<p>x</p>"))

    def test_css_with_script_word_in_comment(self):
        self.assertFalse(freeze.looks_like_html(
            "/* script and main notes */\nbody { margin: 0; }"))


class FreezeHTMLTest(unittest.TestCase):
    PAGE = "https://example.test/dir/page.html"

    def test_inlines_css(self):
        src = ('<html><head><link rel="stylesheet" href="a.css"></head>'
               "<body><main>x</main></body></html>")
        fetched = {"https://example.test/dir/a.css":
                   "body { background: url(img.png); }"}
        out = freeze.freeze_html(src, self.PAGE, fetched.__getitem__)
        self.assertIn('<style data-frozen-from="https://example.test/dir/a.css">',
                      out)
        self.assertIn("url(https://example.test/dir/img.png)", out)
        self.assertNotIn("<link", out)

    def test_html_shell_is_skipped(self):
        src = ('<html><head><link rel="stylesheet" href="/x.css"></head>'
               "<body><main>x</main><script>1</script></body></html>")
        stripped = freeze.tag_counts(
            src.replace("<script>1</script>", ""))
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            out = freeze.freeze_html(src, self.PAGE, lambda url: HTML_SHELL)
        self.assertEqual(freeze.tag_counts(out), stripped)
        self.assertIn("<!-- frozen: skipped non-CSS stylesheet: "
                      "https://example.test/x.css -->", out)
        self.assertIn("skipped non-CSS response", err.getvalue())

    def test_script_is_stripped(self):
        src = "<html><body><script>alert(1)</script><p>hi</p></body></html>"
        out = freeze.freeze_html(src, self.PAGE, lambda url: "")
        self.assertNotIn("<script", out)
        self.assertIn("<p>hi</p>", out)


class CheckContaminationTest(unittest.TestCase):
    def test_raises_on_increase(self):
        before = {"script": 1, "main": 1, "html": 1}
        after = {"script": 3, "main": 1, "html": 1}
        with self.assertRaises(SystemExit) as cm:
            freeze.check_contamination(before, after)
        self.assertIn("script", str(cm.exception))

    def test_silent_when_equal_or_lower(self):
        c = {"script": 2, "main": 1, "html": 1}
        freeze.check_contamination(c, dict(c))
        freeze.check_contamination(c, {"script": 0, "main": 1, "html": 0})


if __name__ == "__main__":
    unittest.main()
