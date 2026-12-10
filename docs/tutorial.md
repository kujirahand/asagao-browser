# Tutorial

[日本語版](tutorial-ja.md)

The `asagao` command is a small web browser, an HTML-to-PDF converter and a page scraper in one. This tutorial walks through the four things you will do most: open a page in the browser, save a page as PDF, take a screenshot, and pull data out of a page.

## 1. Install it

Prebuilt binaries for Linux, macOS and Windows are on the [GitHub Releases page](https://github.com/kujirahand/asagao-browser/releases). To install the latest release from the command line:

```sh
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1 | iex
```

The binaries are unsigned, so downloading them in a browser makes the OS block them (Gatekeeper / SmartScreen); installing with these scripts avoids that, and they verify the SHA-256 checksum before installing.

One thing to know: there are two builds. The installer above gives you the **browser build**, the `asagao` command — the full build with the browser window, JavaScript, and `render`, `lint` and `query`, so it covers this whole tutorial. There is also a smaller command-line build, the `gao` command (the `gao_...` archives on the same Releases page): it has `render`, `lint` and `query` with JavaScript, but no browser window, for headless servers and scripts.

If you have Go installed, you can also install the command-line build with `go install` (no browser window; add `-tags asagao_js` for JavaScript, and rename the binary to `gao` if you want it to call itself that):

```sh
go install github.com/kujirahand/asagao-browser/cmd/asagao@latest
go install -tags asagao_js github.com/kujirahand/asagao-browser/cmd/asagao@latest
```

To build from source (Go and [just](https://github.com/casey/just); the GUI part needs your platform's libraries, see the [development guide](development.md)):

```sh
git clone https://github.com/kujirahand/asagao-browser.git
cd asagao-browser
just build   # writes the full build to bin/asagao (bin/asagao.exe on Windows)
```

The source build is not on your `PATH`, so in the rest of this tutorial read `asagao` as `./bin/asagao` (or `./bin/asagao.exe` on Windows) if you built it yourself. Either way, check that it worked:

```sh
asagao version
```

## 2. Open a page in the browser

This section needs the browser build (see section 1). Give `asagao browser` a URL, and the page opens in a browser window:

```sh
asagao browser https://example.com
```

A local HTML file works too — pass its path instead of a URL. For example, the `hello.html` you will create in the next section opens the same way:

```sh
asagao browser hello.html
```

Links are clickable, and Alt+Left goes back, like in any browser. Pages open in tabs: Cmd/Ctrl+T opens a new tab (it starts at `about:blank`), Cmd/Ctrl+W closes the front tab (closing the last one closes the window), Ctrl+Tab / Ctrl+Shift+Tab switch tabs, Cmd/Ctrl+1–9 pick a tab, and Cmd/Ctrl+click on a link opens it in a new background tab. This is also the quickest way to check how asagao itself renders a page before you convert or scrape it.

## 3. Save HTML as PDF

First create a file named `hello.html` with the following content. It is a minimal example with a heading, a paragraph, a list, a table, and styling in a `<style>` element.

```html
<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<style>
  body { font-size: 12pt; margin: 48px; }
  h1 { font-size: 20pt; color: #205090; }
  table { border: 1px solid #333; }
  th, td { border: 1px solid #333; padding: 4px 8px; }
</style>
</head>
<body>
<h1>My first PDF</h1>
<p>This PDF was made with asagao. Japanese text such as こんにちは works as-is, too.</p>
<ul>
  <li>Headings and paragraphs</li>
  <li>Lists</li>
  <li>Tables</li>
</ul>
<table>
  <tr><th>Item</th><th>Value</th></tr>
  <tr><td>Page size</td><td>A4</td></tr>
  <tr><td>Font</td><td>Chosen automatically</td></tr>
</table>
</body>
</html>
```

Convert it:

```sh
asagao render -format pdf hello.html
```

This creates `hello.pdf` in the same folder. Open it and you should see a PDF with a large blue heading and a table with borders.

To change the output file or the page settings, pass options:

```sh
asagao render -o out.pdf -page-size A4 -margin 48 hello.html   # output file and margins (the margin is in points)
asagao render -format pdf -scale 0.95 hello.html                # shrink everything to 95%
asagao render -format pdf -footer "{page} / {pages}" hello.html # page numbers in the footer
```

On Linux and macOS you can also pipe input and write the PDF to stdout:

```sh
cat hello.html | asagao render -format pdf -o - > hello.pdf
```

(On Windows, write to a file with `-o hello.pdf` instead of piping.)

A web page can also be converted directly from its URL — there is no need to save the page to a file first:

```sh
asagao render -format pdf https://api.aoikujira.com/ip/
```

This creates `ip.pdf`, a PDF of the Kujira Web API's IP page. The page's relative stylesheets and images are fetched along with it, so the PDF looks like the page. Use `-o` to choose the output file name, as with a local file.

One more thing worth knowing: Markdown files convert the same way (`asagao render -format pdf notes.md`).

## 4. Take a screenshot

`asagao render` without `-format pdf` renders a page headlessly — no window opens — and `-format png` saves what the page looks like. The input can be a URL:

```sh
asagao render -format png https://api.aoikujira.com/ip/ -o ip.png
```

This saves a PNG of the Kujira Web API's IP page. Local files work the same way, and two options are handy:

```sh
asagao render -format png -scale 1 hello.html   # scale 1 is screen resolution; the default 2 is sharper
asagao render -format text https://example.com   # the page as plain text, written to example.txt
```

Other formats are `svg` (the page as vector drawing commands), `dom` (the parsed document tree) and `json` (every drawn item with its position) — see the [reference](reference.md).

## 5. Pull data out of a page (scraping)

`asagao query` extracts the elements a CSS selector matches and prints them as JSON: the tag, attributes, text and position of each match. That makes it a scraping tool — point it at a page, name what you want with a selector in the syntax `querySelector` uses (the [reference](reference.md#querying-elements-asagao-query) lists the supported set), and process the JSON with whatever tool you like.

### Extract a table

Take the table in `hello.html` from section 3. One selector for the rows is all it takes:

```sh
asagao query "table tr" hello.html
```

```json
{
  "selector": "table tr",
  "input": "hello.html",
  "count": 3,
  "matches": [
    {"index": 0, "tag": "tr", "text": "Item Value", "html": "<tr><th>Item</th><th>Value</th></tr>", "line": 16, "path": "/html/body/table[1]/tbody[1]/tr[1]", "box": {"page": 0, "x": 55.58, "y": 111.3, "width": 130.58, "height": 12}},
    {"index": 1, "tag": "tr", "text": "Page size A4", "html": "<tr><td>Page size</td><td>A4</td></tr>", "line": 17, "path": "/html/body/table[1]/tbody[1]/tr[2]", "box": {"page": 0, "x": 43.5, "y": 130.8, "width": 79.18, "height": 12}}
  ]
}
```

(One match is left out here, and a match with an `id`, a `class` or other attributes also carries them — empty ones are omitted.) The `text` field is the row's text with whitespace collapsed, so a table becomes a list of rows you can split and use directly. Save the result with `-o`, and note the exit code: `0` when something matched, `1` when nothing did — scripts can test for that.

### Extract links from a live page: the Kujira Web API

The same command works on URLs. The [Kujira Web API](https://api.aoikujira.com/) is a collection of small public APIs; its [IP information page](https://api.aoikujira.com/ip/) explains an API that reports your connection's IP address, host name and browser. The endpoint URLs are written in the page as links, so pull every link out of it:

```sh
asagao query "a" https://api.aoikujira.com/ip/
```

Among the matches you will find the three endpoint links, each with its `href` in `attributes`:

```
http://api.aoikujira.com/ip/xml
http://api.aoikujira.com/ip/json
http://api.aoikujira.com/ip/ini
```

That is the pattern to remember: use `asagao query` to discover and extract what a page contains — links, tables, headings — and when a site offers a real API like this one, call the API for the data itself. In the browser build and in source builds, the page's scripts run before extraction, so content the page builds with JavaScript can be extracted too (in the `gao` build the scripts run the same way; `-nojs` turns scripts off).

### Process the JSON with `jq`

The JSON from `asagao query` pipes straight into `jq`. Start by looking at the whole report:

```sh
asagao query "a" https://api.aoikujira.com/ip/ | jq .
```

You can also pull out just the fields you want — here, the list of link targets:

```sh
asagao query "a" https://api.aoikujira.com/ip/ | jq -r '.matches[].attributes.href'
```

Or make a tab-separated list of text and link target, or look at only the count or the first match:

```sh
asagao query "a" https://api.aoikujira.com/ip/ | jq -r '.matches[] | [.text, .attributes.href] | @tsv'
asagao query "a" https://api.aoikujira.com/ip/ | jq '.count'
asagao query "a" https://api.aoikujira.com/ip/ | jq '.matches[0]'
```

When you would rather read the result as a table, change the format with `-format` instead of using `jq`: `csv` and `tsv` are easy to hand to a spreadsheet or another command, and `html` writes a table page you can open in a browser (the default is `json`):

```sh
asagao query "a" -format tsv https://api.aoikujira.com/ip/
asagao query "a" -format html -o links.html https://api.aoikujira.com/ip/
```

## 6. Docker

If you would rather not install anything on the host, build the image once and render inside a container. It bundles the fonts, including Japanese.

```sh
# Clone the repository
git clone https://github.com/kujirahand/asagao-browser.git
cd asagao-browser
# Build the Docker image
docker build -t asagao-browser .
docker run --rm -v "$PWD:/work" asagao-browser render hello.html -o hello.png
```

See the [Docker guide](docker.md) for more.

## 7. Next steps

- Check a page before publishing it: `asagao lint` reports what asagao cannot display correctly, and a rule file can tune which findings fail your CI — see [Linting](reference.md#linting-asagao-lint) in the reference.
- Change the appearance: edit the contents of the `<style>` element. The available HTML elements and CSS are listed in [reference.md](reference.md).
- Start a new page in a PDF: put `<page-break></page-break>` where the next page should begin, for example `<p>Page 1</p><page-break></page-break><p>Page 2</p>`. Leading, trailing, and repeated `<page-break>` elements do not create blank pages.
- Drive the browser from a program: run your own JavaScript with [`gao run`](driver.md), or control asagao from Python or Node.js with a stock Selenium client through [`gao serve`](selenium-webdriver.md).
- Use it from a Go program: see the [library guide](library.md).
- [examples/](../examples/) contains HTML and Markdown samples in Japanese and English.
