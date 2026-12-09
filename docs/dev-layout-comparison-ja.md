# Chrome とのレイアウト比較 — Frozen DOM によるジオメトリ差分

アサガオのレイアウトを Chrome と系統的に比較する方法と、見つかった差異を1件ずつ検証する方法を記録する開発ノートです。Issue #527 で確立し、Issue #532（box-sizing）と Issue #531（マージン相殺）の発見と修正に使いました。

## 考え方

- **主軸はジオメトリです。** 全要素の border box（大きさと、親に対する相対位置）を両エンジンで比べます。差異の集まりの中で最初にズレた要素が「根本原因（Root Cause）」で、バグはそこにあります。子孫のズレはたいていその巻き添えです。
- **ピクセル差分は主軸にしません。** 描画バックエンドが違う（フォントのラスタライズ、アンチエイリアス）ため、ピクセルの完全一致は原理的に不可能です。スクリーンショットは人間が並べて見る確認用にとどめます。
- **凍結は1回、比較は何度でも。** 実ページは実行のたびに変わります（広告、時刻、A/B テスト）。ページを1回だけ Frozen DOM として固定し、両エンジンにはその固定入力を何度でも読ませます。

## 固定条件

レイアウト結果は、条件をそろえたときにだけ比較できます。

| 条件 | 値 | 理由 |
| --- | --- | --- |
| レイアウト幅 | **794 CSS px** | アサガオのヘッドレス描画は A4 固定で、595.28pt ÷ 0.75 = 794px。Chrome 側は `--window-size=794,1123` で合わせます。 |
| スクロールバー | Chrome 側で隠す | `--hide-scrollbars` を付けないと Chrome がスクロールバー幅（約15px）を差し引き、あらゆる幅がその分ズレます。 |
| 単位 | アサガオは pt なので 0.75 で割る | `gao query` の返値は pt、Chrome は CSS px です。 |
| スナップショット | 両エンジンで同じ凍結入力 | 後述の Frozen DOM を参照。 |
| ネットワーク | 実ページ取得時は両者とも同じプロキシ | ネットワークによっては直接接続を拒否するサイトがあります。取得できる経路で凍結し、比較はオフラインで行います。 |

## 実行方法: just レシピ

以下の手順全体は、1つのレシピにまとめてあります。

```sh
just frozen-diff https://example.org/
just frozen-diff path/to/page.html outdir
```

対象は URL でもローカル HTML ファイルでも構いません。レシピは `scripts/layout-diff/frozen_diff.sh` を実行し、凍結・両エンジンの box 採取・差分までを通して、結果を `out/frozen-diff/<名前>/`（outdir を指定すればそこ）へ書きます（`frozen.html`、`chrome.json`、`asagao.json`、`diff.txt`）。Chrome が必要です（自動検出、`CHROME_BIN` で上書き可）。プロキシが要るサイトは `ASAGAO_PROXY=http://127.0.0.1:8888` のように渡します。ビルド済みの `gao` は `GAO_BIN` で渡せます（無ければスクリプトが出力先へビルドします）。差分の調整は `THRESHOLD`、`TOP`、`ALL` で行います。

## 手順

### 1. Chrome 側の参照を採取する

静的フィクスチャの場合は、HTML をコピーして `</body>` の直前に抽出スクリプト（付録A）を差し込みます。実ページの場合は、まず JavaScript 実行後の DOM を取ります。

```sh
chrome --headless=new --disable-gpu --no-sandbox --hide-scrollbars \
  --window-size=794,1123 --virtual-time-budget=5000 \
  --dump-dom "https://example.org/" > dump.html
```

`--dump-dom` はスクリプト実行後のシリアライズ済み DOM を返すので、それ自体が凍結済み DOM です。次に `freeze.py`（付録C）で自己完結したファイルにします。`<link>` のスタイルシートを `<style>` にインライン化し、`url(...)` と相対 `href`/`src` を絶対 URL に書き換え、`<script>` 要素を取り除きます（スクリプトが二度目に走ると両エンジンが食い違います）。

凍結ファイルにも同じように抽出スクリプトを差し込んで Chrome で開きます。スクリプトは全要素のパス・border box の大きさ・親相対位置を JSON にして `<pre id="__boxdump">` へ書き、`--dump-dom` がそれを持ち帰ります。

### 2. アサガオ側を採取する

```sh
gao query '*' frozen.html > asagao.json
```

`query` は box を持つ全要素についてレイアウトの BoxGeometry（border box）を返します。形式の違いが2点ありますが、差分ツールが正規化します。Chrome のパスは 0 始まりで常に添字付き（`html[0]/body[0]/div[2]`）、アサガオは 1 始まりで `html`/`head`/`body` は添字なし・先頭に `/` が付きます。

### 3. 差分を取る

```sh
python3 layout_diff.py --chrome chrome.json --asagao asagao.json \
  --threshold 4 --top 20 --all 10
```

出力は3部構成です。

1. **要素数。** DOM の数が食い違ったら、そこで止まってください。両エンジンが同じ文書をパースしていないので、原因が分かるまでジオメトリ比較に意味はありません。
2. **根本原因。** 差異の集まりごとに、最も浅い（最初にズレた）要素を代表として、Chrome とアサガオの大きさと親相対位置を並べます。作業対象はこの一覧です。
3. **個別の最大差分**（`--all N`）。クラスタ化では隠れてしまう単独要素の誤り（0×0 のロゴなど）を見つけるのに使います。

`html` 要素自体は比較から除きます（アサガオ内部の box は CSS の box ではありません）。`body` は原点を基準に比較します。

## 差異を検証する

差分の1件は「どこが食い違うか」を示すだけで、「なぜか」は示しません。検証は次の順序で行います。

1. **切り離す。** 根本原因の要素と、関係する祖先とスタイルだけを含む最小フィクスチャを作ります。スタイルは凍結ページからコピーし、記憶で書き直さないでください。
2. **単体で再現させる。** 最小フィクスチャに同じ抽出を両エンジンでかけます。再現すれば原因はそのフィクスチャの中にあります。再現しなければ、外側との相互作用が原因なので、フィクスチャを少しずつ広げます。
3. **エンジンのコードを読むのはここから。** 落ちる最小フィクスチャがあれば、関係するプロパティとコード経路はたいてい特定できます（プロパティ1つ、関数1つ）。
4. **修正後は2つの水準で再確認する。** 最小フィクスチャが差分ゼロになること、そして凍結ページ全体を再比較すること。クラスタが消え、`body` の高さの差が縮むはずです。フィクスチャだけ直っても、実ページの別の場所を壊しているかもしれません。

### AI にログを渡す場合

この手順は通して AI と一緒に回したもので、渡すものとして正しいのは差分の出力です。

- **渡してよいもの**: `layout_diff.py` の出力（根本原因と最大差分）。原因の水準まで圧縮済みで、数十行で全体像が伝わります。
- **渡してはいけないもの**: ページ全体の生の box JSON。数百要素分の数値の羅列は信号が埋もれます。人間にも AI にも切り分けできません。
- **併せて渡すもの**: 最小フィクスチャ（または凍結 HTML）と、根本原因要素の正確なスタイル。AI が理論を立てる前に再現できるようにするためです。
- 切り離しの工程を明示的に頼んでください。ログからいきなりコード変更に飛ぶ AI は、偶然と原因を分ける工程を飛ばしています。

実例:

- **box-sizing（Issue #532）。** gutenberg.org の比較で根本原因は1件、flex のグリッドが +403px でした。最小フィクスチャ（アイテムに `flex-basis: 330px; padding: 19px 24px`）だけで再現し（アサガオ 380px、Chrome 330px）、`box-sizing: border-box` が高さと flex アイテム寸法に効いていないことが分かりました。
- **マージン相殺（Issue #531）。** 小さいフィクスチャ2本が `body` の高さだけ食い違い、符号は逆でした。最小フィクスチャ（高さ50px・`margin-bottom: 16px` の子）で再現し、末尾の子の下マージンを Chrome は親をすり抜けて相殺するのに、アサガオは親の中に残していることが分かりました。切り離しの過程で見つけた落とし穴も記録します。`</body>` 直前の改行（空白だけのテキスト）がマージンの隣接を壊す扱いだと、実文書では相殺が黙って全く効かなくなります。

## 落とし穴

- **スクロールバー幅。** `--hide-scrollbars` を忘れると Chrome 側の `body` が 794px でなく 779px になり、あらゆる幅が汚染されます。
- **ページ全体の高さと box の高さは別物。** 相殺されたマージンはスクロール領域に残るため、ページ全体の高さは一致しても個々の box は食い違うことがあります。合計でなく box を比べてください。
- **フォント。** フォントスタックが違うため、レイアウトの理屈が合っていても文字幅は1〜2px 違います。文字幅の完全一致でなく、構造と padding・border 込みの寸法で判断してください。
- **インライン要素。** インライン要素の box は、行ごとの断片の和集合に padding と border を加えたものです（Issue #529）。空のインライン要素は断片を作らないため box がありません。
- **リソースの確実性。** 画像と Web フォントは両側とも実際に読み込まれてから採取してください。画像が欠けると高さが変わります。ページが落ち着いてから凍結します（Chrome 側は `--virtual-time-budget`）。
- **実ページは動く。** 今日の Chrome の採取と、明日の実サイトに対するアサガオの実行を比べないでください。先に凍結します。

## 付録A — extract.js（Chrome 側の抽出）

```js
// Geometry extractor injected into the Chrome-side copy of a fixture.
// Walks every element, computes a stable path, the border-box size and
// the position relative to the parent element, then writes JSON into
// <pre id="__boxdump"> so `chrome --headless --dump-dom` can return it.
(function () {
  function pathOf(el) {
    var parts = [];
    var cur = el;
    while (cur && cur.nodeType === 1) {
      var idx = 0;
      var sib = cur.previousElementSibling;
      while (sib) { if (sib.tagName === cur.tagName) idx++; sib = sib.previousElementSibling; }
      parts.unshift(cur.tagName.toLowerCase() + '[' + idx + ']');
      cur = cur.parentElement;
    }
    return parts.join('/');
  }
  function collect() {
    var out = [];
    var all = document.querySelectorAll('*');
    for (var i = 0; i < all.length; i++) {
      var el = all[i];
      if (el.id === '__boxdump') continue;
      var r = el.getBoundingClientRect();
      var pr = null;
      if (el.parentElement) {
        var p = el.parentElement.getBoundingClientRect();
        pr = { x: r.left - p.left, y: r.top - p.top };
      }
      var lines = 0;
      try { lines = el.getClientRects().length; } catch (e) { /* ignore */ }
      out.push({
        path: pathOf(el),
        id: el.id || '',
        tag: el.tagName.toLowerCase(),
        w: r.width, h: r.height,
        x: r.left + window.scrollX, y: r.top + window.scrollY,
        rel: pr,
        rects: lines
      });
    }
    var pre = document.createElement('pre');
    pre.id = '__boxdump';
    pre.textContent = JSON.stringify({ pageH: document.documentElement.scrollHeight, boxes: out });
    document.body.appendChild(pre);
  }
  if (document.readyState === 'complete') collect();
  else window.addEventListener('load', collect);
})();
```

## 付録B — layout_diff.py（差分ツール）

```python
#!/usr/bin/env python3
"""layout_diff.py - Stage-1 MVP geometry diff for Issue #527.

Compares element boxes between Chrome (reference) and asagao for one
static HTML fixture, following the design fixed in Issue #527:

- Compare SIZE (w/h) and PARENT-RELATIVE position, not absolute coords,
  so one early shift does not flood the report with cascade noise.
- Report only the SHALLOWEST elements whose diff exceeds the threshold
  (the root causes); descendants of a reported element are suppressed.
- DOM structure is checked first: paths present on only one side are
  listed separately (that is a DOM/JS problem, not a layout problem).
- Units are CSS px. asagao boxes are points, converted with /0.75.

Inputs:
  --chrome  chrome.json produced from the injected extractor
            (see extract.js; <name>.chrome.json next to the fixture)
  --asagao  JSON output of `gao query '*' fixture.html`
  --threshold  px threshold for size / relative-position diffs (default 4)

Exit code: 0 = no root-cause diffs, 1 = diffs found, 2 = usage error.
"""
import argparse
import json
import re
import sys

PT_TO_PX = 1.0 / 0.75


def chrome_key(box):
    """Convert a Chrome extractor path to the asagao NodePath format.

    Chrome: html[0]/body[0]/div[1]/div[0]  (0-based, index always shown)
    asagao: html/body/div[2]/div[1]        (1-based, html/head/body bare)
    """
    parts = []
    for seg in box["path"].split("/"):
        m = re.fullmatch(r"([a-z0-9_-]+)\[(\d+)\]", seg)
        if m is None:
            # Unknown segment shape (should not happen with extract.js,
            # which always emits tag[index]): keep it verbatim instead
            # of crashing, so the path shows up as a DOM difference.
            parts.append(seg)
            continue
        tag, idx = m.group(1), int(m.group(2))
        if tag in ("html", "head", "body"):
            parts.append(tag)
        else:
            parts.append(f"{tag}[{idx + 1}]")
    return "/".join(parts)


def load_chrome(path):
    data = json.load(open(path))
    out = {}
    for b in data["boxes"]:
        if b["tag"] in ("script", "style", "meta", "title", "link"):
            continue
        out[chrome_key(b)] = b
    return out


def load_asagao(path):
    """Returns (all_paths, boxed). all_paths covers every matched element
    (for the DOM structure check); boxed only those the layout gave a box.

    Stage-0 finding (Issue #527): `gao query` currently attaches a box
    only to elements that emit a layout item themselves, so containers
    such as a plain flex div, table/tr/tbody, html and body have no box.
    Geometry is therefore compared for boxed elements only, with the
    parent-relative position taken against the nearest boxed ancestor.
    """
    data = json.load(open(path))
    all_paths = set()
    out = {}
    for m in data["matches"]:
        if m["tag"] in ("script", "style", "meta", "title", "link"):
            continue
        p = m["path"].lstrip("/")
        all_paths.add(p)
        if m.get("box") is None:
            continue
        bx = m["box"]
        out[p] = {
            "path": p,
            "id": m.get("id", ""),
            "tag": m["tag"],
            "w": bx["width"] * PT_TO_PX,
            "h": bx["height"] * PT_TO_PX,
            "x": bx["x"] * PT_TO_PX,
            "y": bx["y"] * PT_TO_PX,
        }
    for p, b in out.items():
        b["rel"] = {"x": b["x"], "y": b["y"]}
        b["relbase"] = None
        parts = p.split("/")
        for i in range(len(parts) - 1, 0, -1):
            anc = "/".join(parts[:i])
            if anc in out:
                if i == 1:
                    # The root element's recorded origin is an internal
                    # artifact in asagao (its box can start far off-page);
                    # the document origin is (0,0) in both engines.
                    b["rel"] = {"x": b["x"], "y": b["y"]}
                else:
                    b["rel"] = {"x": b["x"] - out[anc]["x"], "y": b["y"] - out[anc]["y"]}
                b["relbase"] = anc
                break
    return all_paths, out


def chrome_relbase(chrome, p):
    parts = p.split("/")
    for i in range(len(parts) - 1, 0, -1):
        anc = "/".join(parts[:i])
        if anc in chrome:
            return anc
    return None


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--chrome", required=True)
    ap.add_argument("--asagao", required=True)
    ap.add_argument("--threshold", type=float, default=4.0)
    ap.add_argument("--top", type=int, default=20)
    ap.add_argument("--all", type=int, default=0,
                    help="also list the N largest individual diffs")
    args = ap.parse_args()

    chrome = load_chrome(args.chrome)
    asagao_paths, asagao = load_asagao(args.asagao)
    th = args.threshold

    only_chrome = sorted(set(chrome) - asagao_paths)
    only_asagao = sorted(asagao_paths - set(chrome))
    common = sorted(set(chrome) & set(asagao))

    print(f"elements: chrome={len(chrome)} asagao-dom={len(asagao_paths)} asagao-boxed={len(asagao)} compared={len(common)}")
    if only_chrome or only_asagao:
        print("== DOM structure differences (not layout) ==")
        for p in only_chrome:
            print(f"  chrome only: {p}")
        for p in only_asagao:
            print(f"  asagao only: {p}")

    diffs = []
    for p in common:
        if p == "html":
            # The root element's box has different semantics in the two
            # engines (asagao records an internal root box, Chrome the
            # document box); it carries no layout signal, so it is
            # excluded from the geometry comparison.
            continue
        c, a = chrome[p], asagao[p]
        dw, dh = a["w"] - c["w"], a["h"] - c["h"]
        drx = dry = 0.0
        if a["relbase"] is not None and a["relbase"] in chrome:
            base = chrome[a["relbase"]]
            crel = {"x": c["x"] - base["x"], "y": c["y"] - base["y"]}
        else:
            crel = {"x": c["x"], "y": c["y"]}
        drx, dry = a["rel"]["x"] - crel["x"], a["rel"]["y"] - crel["y"]
        c = dict(c, rel=crel)
        worst = max(abs(dw), abs(dh), abs(drx), abs(dry))
        if worst > th:
            diffs.append((p, c, a, dw, dh, drx, dry, worst))

    # root causes only: drop any diff whose ancestor is also a diff
    diff_paths = {d[0] for d in diffs}
    roots = []
    for d in diffs:
        parts = d[0].split("/")
        ancestors = {"/".join(parts[:i]) for i in range(1, len(parts))}
        if not (ancestors & diff_paths):
            roots.append(d)
    roots.sort(key=lambda d: -d[7])

    print(f"== geometry diffs over {th:g}px: {len(diffs)} elements, {len(roots)} root causes ==")
    for p, c, a, dw, dh, drx, dry, worst in roots[: args.top]:
        label = f"#{a['id']}" if a["id"] else ""
        print(f"  {p} {label}")
        print(f"    size  chrome {c['w']:.1f}x{c['h']:.1f}  asagao {a['w']:.1f}x{a['h']:.1f}  (dw {dw:+.1f}, dh {dh:+.1f})")
        arel = a["rel"] or {"x": 0.0, "y": 0.0}
        print(f"    rel   chrome ({c['rel']['x']:.1f},{c['rel']['y']:.1f})  asagao ({arel['x']:.1f},{arel['y']:.1f})  (d {drx:+.1f},{dry:+.1f})  [base: {a.get('relbase') or 'page'}]")
    if args.all:
        ranked = sorted(diffs, key=lambda d: -d[7])
        print(f"== largest individual diffs (top {args.all}) ==")
        for p, c, a, dw, dh, drx, dry, worst in ranked[: args.all]:
            label = f"#{a['id']}" if a["id"] else ""
            print(f"  {p} {label}  size d({dw:+.1f},{dh:+.1f})  rel d({drx:+.1f},{dry:+.1f})  chrome {c['w']:.0f}x{c['h']:.0f} asagao {a['w']:.0f}x{a['h']:.0f}")
    return 1 if roots else 0


if __name__ == "__main__":
    sys.exit(main())
```

## 付録C — freeze.py（Frozen DOM の作成）

```python
#!/usr/bin/env python3
"""Freeze a Chrome --dump-dom snapshot into a self-contained HTML file.

- inlines <link rel=stylesheet> as <style> (fetched over HTTP), rewriting
  url(...) references to absolute URLs
- decodes fetched stylesheets tolerantly (BOM, @charset, UTF-8, Shift_JIS,
  EUC-JP, then UTF-8 with replacement), so a legacy-encoded CSS never aborts
  the freeze
- skips stylesheet URLs that answer with an HTML document (SPA fallback
  pages) instead of inlining them, leaving an HTML comment in their place
- absolutizes relative href/src attributes against the page URL
- drops <script> elements (the dump is already the post-JS DOM; scripts
  must not run again and diverge the two engines)
- contamination guard: aborts if inlining/absolutizing increased the number
  of <script>, <main> or <html> tags compared with the script-stripped dump

Usage: freeze.py <dump.html> <page-url> <out.html>
"""
import codecs
import re
import subprocess
import sys
from urllib.parse import urljoin

GUARDED_TAGS = ("script", "main", "html")


def fetch_bytes(url: str) -> bytes:
    out = subprocess.run(["curl", "-sL", "-m", "30", url],
                         capture_output=True)
    if out.returncode != 0:
        msg = out.stderr.decode("utf-8", errors="replace")
        raise SystemExit(f"fetch failed: {url}: {msg}")
    return out.stdout


def decode_text(data: bytes) -> str:
    """Decode bytes to str; never raises."""
    if data.startswith(codecs.BOM_UTF8):
        try:
            return data.decode("utf-8-sig")
        except UnicodeDecodeError:
            pass
    elif data.startswith((codecs.BOM_UTF16_LE, codecs.BOM_UTF16_BE)):
        try:
            return data.decode("utf-16")
        except UnicodeDecodeError:
            pass

    head = data[:1024].decode("latin-1")
    m = (re.search(r"@charset\s+[\"']([^\"']+)[\"']", head, re.I)
         or re.search(r"charset\s*=\s*[\"']?([\w.:-]+)", head, re.I))
    if m:
        try:
            name = codecs.lookup(m.group(1).strip().lower()).name
            return data.decode(name)
        except (LookupError, UnicodeDecodeError):
            pass

    for enc in ("utf-8", "shift_jis", "euc_jp"):
        try:
            return data.decode(enc)
        except UnicodeDecodeError:
            pass
    return data.decode("utf-8", errors="replace")


def fetch_text(url: str) -> str:
    return decode_text(fetch_bytes(url))


fetch = fetch_text


def looks_like_html(text: str) -> bool:
    """True when text is an HTML document rather than CSS.

    CSS that legitimately contains "<script" etc. inside a declaration value
    within the first 1024 chars is misdetected; acceptable collateral for a
    measurement tool.
    """
    if re.match(r"\s*<(!doctype|html)", text, re.I):
        return True
    return re.search(r"<(script|main|html)\b", text[:1024], re.I) is not None


def tag_counts(s: str) -> dict:
    return {t: len(re.findall(r"<" + t + r"\b", s, re.I))
            for t in GUARDED_TAGS}


def check_contamination(before: dict, after: dict) -> None:
    grew = [t for t in GUARDED_TAGS if after.get(t, 0) > before.get(t, 0)]
    if grew:
        detail = ", ".join(f"{t}: {before.get(t, 0)} -> {after.get(t, 0)}"
                           for t in GUARDED_TAGS)
        raise SystemExit("frozen: contamination detected, tag counts "
                         f"increased ({detail})")


def absolutize_css(css: str, css_url: str) -> str:
    def rep(m):
        ref = m.group(2).strip('\'"')
        if ref.startswith(("data:", "http:", "https:", "#")):
            return m.group(0)
        return f"url({urljoin(css_url, ref)})"
    return re.sub(r"url\(\s*(['\"]?)([^)'\"]+)\1\s*\)", rep, css)


def freeze_html(src: str, page_url: str, fetch_text_fn) -> str:
    src = re.sub(r"<script\b[^>]*>.*?</script>", "", src, flags=re.S | re.I)
    src = re.sub(r"<script\b[^>]*/>", "", src, flags=re.I)
    before = tag_counts(src)

    def inline_link(m):
        tag = m.group(0)
        if 'rel="stylesheet"' not in tag and "rel='stylesheet'" not in tag:
            return tag
        hm = re.search(r'href="([^"]+)"', tag) or re.search(r"href='([^']+)'", tag)
        if not hm:
            return tag
        css_url = urljoin(page_url, hm.group(1))
        text = fetch_text_fn(css_url)
        if looks_like_html(text):
            print(f"frozen: warning: skipped non-CSS response for {css_url}",
                  file=sys.stderr)
            return f"<!-- frozen: skipped non-CSS stylesheet: {css_url} -->"
        css = absolutize_css(text, css_url)
        return f'<style data-frozen-from="{css_url}">\n{css}\n</style>'

    src = re.sub(r"<link[^>]*>", inline_link, src)

    def abs_attr(m):
        attr, ref = m.group(1), m.group(2)
        if ref.startswith(("data:", "http:", "https:", "#", "mailto:", "file:")):
            return m.group(0)
        return f'{attr}="{urljoin(page_url, ref)}"'

    src = re.sub(r'(src|href)="([^"]+)"', abs_attr, src)
    check_contamination(before, tag_counts(src))
    return src


def main() -> None:
    dump_path, page_url, out_path = sys.argv[1], sys.argv[2], sys.argv[3]
    with open(dump_path, encoding="utf-8", errors="replace") as f:
        src = f.read()
    src = freeze_html(src, page_url, fetch_text)
    with open(out_path, "w", encoding="utf-8") as f:
        f.write(src)
    print(f"frozen: {out_path} ({len(src)} bytes)")


if __name__ == "__main__":
    main()
```
