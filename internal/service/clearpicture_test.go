package service

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"testing"
)

func pngOf(t *testing.T, paint func(img *image.NRGBA)) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	paint(img)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Black lettering on nothing is seen against the backdrop, a picture with
// nothing in it is blank, and one that is not see-through stays as it is.
func TestOnBackdrop(t *testing.T) {
	lettering := pngOf(t, func(img *image.NRGBA) {
		for x := 10; x < 50; x++ {
			for y := 28; y < 36; y++ {
				img.Set(x, y, color.Black)
			}
		}
	})
	got, blank := onBackdrop(lettering)
	if blank || http.DetectContentType(got) != "image/jpeg" {
		t.Fatalf("lettering: blank %v, %s", blank, http.DetectContentType(got))
	}
	img, _, err := image.Decode(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if edge, ink := luma(img.At(2, 2)), luma(img.At(30, 32)); edge < 0x80 || ink > 0x20 {
		t.Errorf("backdrop %#x, lettering %#x", edge, ink)
	}
	if got, blank := onBackdrop(pngOf(t, func(*image.NRGBA) {})); !blank || got != nil {
		t.Errorf("an empty picture: blank %v, %d bytes", blank, len(got))
	}
	full := pngOf(t, func(img *image.NRGBA) {
		for i := range img.Pix {
			img.Pix[i] = 0xff
		}
	})
	for name, data := range map[string][]byte{"opaque": full, "broken": webpData, "jpeg": jpegData} {
		if got, blank := onBackdrop(data); blank || !bytes.Equal(got, data) {
			t.Errorf("%s: changed", name)
		}
	}
}

func luma(c color.Color) uint8 { return color.GrayModel.Convert(c).(color.Gray).Y }
