# FAQ: 画像の大きさや配置を決めたいときは？

[English version](faq-images.md)

## 画像の大きさを決める

`width` と `height` は CSS でも属性でも使え、規則はブラウザと
同じです。

```html
<img src="photo.jpg" width="240">
<img src="photo.jpg" style="width: 60mm; height: 40mm">
```

- 片方だけ指定: もう片方は画像の縦横比から決まります。
- 両方指定: ちょうどその寸法で描かれます。
- どちらもなし: 自然な寸法で、1 ピクセル = 0.75 pt です
  （400×300 px の画像は 300×225 pt で印刷されます）。

対応形式は PNG、JPEG、GIF です。相対パスは HTML ファイルの
フォルダから解決されます。

## 画像はネットワークから取得しません

`http:` / `https:` のソースは無視されます。ローカルファイルか、
`data:` URI で埋め込んでください。

```html
<img src="data:image/png;base64,iVBORw0KGgo...">
```

文書のフォルダの外にあるファイルは既定では拒否されます。
信頼できる文書の場合だけ `-allow-external-files`（または
`Options.AllowExternalFiles`）を渡してください。読めない・
デコードできない画像は黙ってスキップされます。`-warn` を付けると
知ることができます。

## 装飾の画像: 背景

```css
.cover {
  background-image: url(cover.png);
  background-size: cover;       /* contain、または 120pt 80pt */
  background-repeat: no-repeat;
  background-position: center;
}
```

背景はブロック、表、行、セル、iframe に、`background-color` の
上に描かれます。配置の基準は padding ボックスで、画像は角丸を
含め border ボックスでクリップされます。グラデーションと複数
レイヤーは未対応です（複数書いた場合は最初の層だけが使われ、
`-warn` がそれを報告します）。

関連: [対応リファレンス](reference-ja.md) の5章と7章。
