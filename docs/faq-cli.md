# FAQ: How do I convert many files, use stdin/stdout, or output PNG?

[日本語版](faq-cli-ja.md)

## Many files at once

```sh
html2pdf a.html b.html c.html -o outdir/
```

Each input is converted independently. With several inputs, `-o`
must be an existing directory, and each output takes its input's
name with a `.pdf` (or `.png`) extension. A file that fails is
reported and the rest still convert. Two inputs that would write
the same output — or an output path that *is* one of the inputs —
are refused before anything is converted, so a batch can never
overwrite its own sources.

## Pipes

`-` is standard input / standard output:

```sh
cat in.html | html2pdf - -o - > out.pdf
html2pdf in.html -o - | lp -
```

If input is omitted while stdin is piped, stdin is read. A one-off
snippet can skip files entirely:

```sh
html2pdf -e '<h1>Hello</h1>' -o hello.pdf
```

## PNG instead of PDF

```sh
html2pdf -o page.png in.html        # extension chooses the format
html2pdf -format png in.html
```

PNG writes one file per page (`page-1.png`, `page-2.png`, …) at
`-png-scale` resolution (2 = 144 dpi by default). Multi-page PNG
cannot go to standard output. Headers, footers, backgrounds and
tables render the same as in PDF. When several inputs are converted
at once and one input's page files could overwrite another's (for
example `a.html` together with `a-1.html`), the run stops with an
error before writing anything.

## Markdown

`md2pdf` takes the same flags, plus `-css file` for your own
stylesheet over the default Markdown CSS:

```sh
md2pdf -css style.css README.md -o README.pdf
```

See also: [Tutorial](tutorial.md) and
[Support reference](reference.md), section 11.
