package service

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"

	_ "image/png" // decodes a picture sent as a PNG

	_ "golang.org/x/image/webp" // decodes a sticker and its thumbnail
)

const (
	// maxClearSide bounds a see-through picture laid on a backdrop:
	// stickers are 512 pixels, and a huge one is passed on as it came.
	maxClearSide = 2048
	// seenAlpha is how opaque a pixel must be to be seen, of 0xffff.
	seenAlpha = 0x2000
	// blankShare is the share of a picture, one part in so many, that must
	// be seen for it not to be blank.
	blankShare  = 500
	jpegQuality = 90
)

// backdrop shows both white and black lettering.
var backdrop = color.Gray{Y: 0x90}

// onBackdrop lays a see-through WebP or PNG, as stickers are, on a grey
// backdrop as a JPEG: the model seems to see what is see-through as black, as it
// told a member "the screen is pitch dark" of a sticker (2026-12-28). blank is
// true when nothing in it can be seen, as in the first frame of an animated
// sticker that fades in. Any other picture stays as it is.
func onBackdrop(data []byte) (picture []byte, blank bool) {
	switch http.DetectContentType(data) {
	case "image/webp", "image/png":
	default:
		return data, false
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width > maxClearSide || config.Height > maxClearSide {
		return data, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data, false
	}
	seen, unseen := pixels(img)
	if unseen == 0 {
		return data, false
	}
	if seen*blankShare < seen+unseen {
		return nil, true
	}
	canvas := image.NewRGBA(img.Bounds())
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(backdrop), image.Point{}, draw.Src)
	draw.Draw(canvas, canvas.Bounds(), img, img.Bounds().Min, draw.Over)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, canvas, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return data, false
	}
	return out.Bytes(), false
}

// pixels counts the pixels of img that can be seen and those that cannot.
func pixels(img image.Image) (seen, unseen int) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a >= seenAlpha {
				seen++
			} else {
				unseen++
			}
		}
	}
	return seen, unseen
}
