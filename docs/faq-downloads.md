# FAQ: How do downloads work, and where are files saved?

[日本語版](faq-downloads-ja.md)

When you click a link to a file that cannot be shown as a page — a
ZIP archive, a PDF, a binary — Asagao saves it to disk instead of
rendering it. The page then shows a notice with the file name, the
folder it was saved to and the source URL. The file stays in the
download folder; only the notice page is temporary.

Files are saved only when a page is displayed through the browser's
loader. Other tools that use the same loading code without enabling
downloads do not save files.

## What is downloaded

- Responses with `Content-Disposition: attachment`.
- Links with a `download` attribute (`<a href="..." download>`). The
  attribute's value is used as the file name when the server does not
  send one.
- Responses whose MIME type cannot be displayed, such as
  `application/zip`, `application/pdf` and `application/octet-stream`.

HTML, text, images, JSON and XML (including `+xml` types such as SVG
and Atom) are displayed as usual. Error responses (4xx / 5xx) are
never downloaded.

## Where files are saved

By default, the OS's standard download folder:

- Windows and macOS: the `Downloads` folder in your home directory.
- Linux: the folder named by `XDG_DOWNLOAD_DIR` when it is an
  absolute path, otherwise `~/Downloads`.

The folder is created when missing.

## Changing the folder

Set `download_dir` in the browser configuration file. The file lives
in the per-OS personal data folder: `%APPDATA%\asagao-browser\config.toml`
on Windows, and `~/.config/asagao-browser/config.toml` on macOS and
Linux.

```toml
[browser]
download_dir = "~/Documents/asagao-downloads"
```

The environment variable `ASAGAO_DOWNLOAD_DIR` overrides the file:

```sh
ASAGAO_DOWNLOAD_DIR="$HOME/tmp/dl" asagao https://example.com/
```

A leading `~` is expanded to your home directory, and a relative path
is taken relative to your home directory. Restart the browser after
editing the file.

## File names and limits

- The name comes from `Content-Disposition`, then the `download`
  attribute, then the last part of the URL path, and finally
  `download`. Directory parts and control characters are removed, so
  a server cannot write outside the download folder.
- An existing file is never overwritten: the new file gets a number,
  such as `report (1).zip`.
- A download is limited to 2 GiB. A larger one fails and leaves no
  partial file.
