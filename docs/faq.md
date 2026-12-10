# FAQ

[日本語版](faq-ja.md)

Task-based answers: each page starts from something you want to do and
shows the shortest way to do it with html2pdf-go. For the full list of
supported HTML, CSS and options, see the
[Support reference](reference.md).

## Layout and pages

- [How do I control page breaks?](faq-page-breaks.md) — start a new
  page, keep a box together, keep a heading with its text.
- [How do I set the paper size and orientation?](faq-page-size.md) —
  A4, A5, B5, Letter, a custom size, landscape.
- [How do I set page margins?](faq-margins.md) — one value for all
  sides, a different value per side, or `@page` in CSS.
- [How do I add page numbers, a header or a footer?](faq-header-footer.md)
  — the `-header` / `-footer` templates and their placeholders.

## Content

- [How do I make a clean-looking table?](faq-tables.md) — borders,
  cell padding, header shading, repeated headings, `rowspan` /
  `colspan`.
- [How do I specify fonts?](faq-fonts.md) — installed fonts,
  `-font-dirs`, pinning a font file, bold and italic.
- [How do I size and place images?](faq-images.md) — `width` /
  `height`, aspect ratio, background images.
- [How do I add links, bookmarks and document info?](faq-links-metadata.md)
  — clickable links, the heading outline, title and author.

## Using the tools

- [How do I convert many files, use stdin/stdout, or output PNG?](faq-cli.md)
  — batch conversion, pipes, Markdown input, PNG pages.
- [How do I change the User-Agent?](faq-user-agent.md)
  — the `[browser] user_agent` setting in config.toml and the
  `ASAGAO_USER_AGENT` environment variable.
- [How do downloads work, and where are files saved?](faq-downloads.md)
  — the `[browser] download_dir` setting in config.toml and the
  `ASAGAO_DOWNLOAD_DIR` environment variable.
- [Can I stop tracking and advertising scripts from loading?](faq-script-blocking.md)
  — the opt-in `[browser] block_tracking_scripts` and
  `blocked_script_domains` settings in config.toml.
- [How do I use a proxy server?](faq-proxy.md)
  — the `[proxy] url` setting in config.toml and the
  `ASAGAO_PROXY` environment variable.
- [A page cannot fetch my localhost server. Why?](faq-private-network.md)
  — the Private Network Access guard (Issue #251) and the
  `[security] allow_private_network` setting in config.toml.
- [My CSS is ignored, or characters render as boxes. Why?](faq-troubleshooting.md)
  — check what was skipped with `-warn`, and what `-verbose` says
  about fonts.
