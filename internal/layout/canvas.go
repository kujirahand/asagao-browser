package layout

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
)

// transparentPNG is the 1x1 transparent image drawn for a <canvas> that
// scripts have not painted on. It is stretched to the canvas box, so the
// box is reserved and nothing shows.
var transparentPNG = func() string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		panic(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}()
