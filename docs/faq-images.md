# FAQ: How do I size and place images?

[日本語版](faq-images-ja.md)

## Size an image

`width` and `height` work both as CSS and as attributes, with the
same rules as in a browser:

```html
<img src="photo.jpg" width="240">
<img src="photo.jpg" style="width: 60mm; height: 40mm">
```

- Only one dimension given: the other follows the image's aspect
  ratio.
- Both given: the image is drawn at exactly that size.
- Neither: the natural size, at 0.75 pt per pixel (a 400×300 px
  image prints at 300×225 pt).

PNG, JPEG and GIF are supported. Relative paths are resolved from
the HTML file's folder.

## Images are never fetched from the network

`http:` / `https:` sources are ignored. Use a local file, or embed
the image as a `data:` URI:

```html
<img src="data:image/png;base64,iVBORw0KGgo...">
```

Files outside the document's folder are refused by default; pass
`-allow-external-files` (or `Options.AllowExternalFiles`) only for
documents you trust. An image that cannot be read or decoded is
skipped silently — run with `-warn` to hear about it.

## Decorative images: backgrounds

```css
.cover {
  background-image: url(cover.png);
  background-size: cover;       /* or contain, or 120pt 80pt */
  background-repeat: no-repeat;
  background-position: center;
}
```

Backgrounds paint on blocks, tables, rows, cells and iframes, over
the `background-color`. Positioning is relative to the padding box
and the image is clipped to the border box, including the corner
radius. Gradients and multiple layers are not supported (with
several layers, only the first is used and `-warn` says so).

See also: [Support reference](reference.md), sections 5 and 7.
