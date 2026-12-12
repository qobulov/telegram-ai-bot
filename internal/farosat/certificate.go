package farosat

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"strings"
	"sync"
	"time"
	"unicode"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"
)

// The certificate is drawn twice its size and scaled down, which smooths
// its lines and letters.
const (
	certW, certH = 1600, 1132
	certScale    = 2
)

// The border: a band of interlaced waves between two rules, a rosette in
// each corner, and a fine frame inside it.
const (
	borderMargin = 46.0
	borderBand   = 64.0
	borderInner  = borderMargin + borderBand + 14
)

var (
	paper    = rgb(246, 241, 228)
	ink      = rgb(26, 26, 30)
	greyInk  = rgb(88, 86, 82)
	signInk  = rgb(30, 42, 96)
	ruleGrey = rgb(150, 146, 138)
)

// certFonts are the Go fonts, parsed once.
var certFonts = sync.OnceValues(func() (map[string]*opentype.Font, error) {
	fonts := map[string]*opentype.Font{}
	for name, data := range map[string][]byte{
		"regular": goregular.TTF, "bold": gobold.TTF, "italic": goitalic.TTF,
		"bolditalic": gobolditalic.TTF, "smallcaps": gosmallcaps.TTF,
	} {
		f, err := opentype.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("farosat: parse the %s font: %w", name, err)
		}
		fonts[name] = f
	}
	return fonts, nil
})

// Certificate is the award's certificate made out to name on day, as a
// JPEG: a cream page in a guilloché border of the award's metal, its rank,
// the holder's name, its note, the president's signature and a seal.
func Certificate(award Award, name string, day time.Time) ([]byte, error) {
	fonts, err := certFonts()
	if err != nil {
		return nil, err
	}
	c := &canvas{img: image.NewRGBA(image.Rect(0, 0, certW*certScale, certH*certScale)), fonts: fonts}
	c.paper()
	c.watermark(award)
	c.border(award)
	c.words(award, name, day)
	c.seal(award)
	small := image.NewRGBA(image.Rect(0, 0, certW, certH))
	xdraw.CatmullRom.Scale(small, small.Bounds(), c.img, c.img.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, small, &jpeg.Options{Quality: 92}); err != nil {
		return nil, fmt.Errorf("farosat: encode a certificate: %w", err)
	}
	return out.Bytes(), nil
}

// canvas is the page drawn twice its size; its methods take the page's own
// coordinates.
type canvas struct {
	img   *image.RGBA
	fonts map[string]*opentype.Font
	// cover and touched hold a stroke's pixels while it is drawn.
	cover   []float32
	touched []int32
}

type point struct{ x, y float64 }

// blend lays col over the pixel at x, y with the share a.
func (c *canvas) blend(x, y int, col color.RGBA, a float64) {
	if a <= 0 || !image.Pt(x, y).In(c.img.Rect) {
		return
	}
	a = math.Min(a, 1)
	i := c.img.PixOffset(x, y)
	p := c.img.Pix[i : i+3 : i+3]
	p[0] = uint8(float64(p[0])*(1-a) + float64(col.R)*a)
	p[1] = uint8(float64(p[1])*(1-a) + float64(col.G)*a)
	p[2] = uint8(float64(p[2])*(1-a) + float64(col.B)*a)
	c.img.Pix[i+3] = 255
}

// paper fills the page with cream, a faint grain and edges a little
// darker.
func (c *canvas) paper() {
	b := c.img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dx, dy := (float64(x)/w-0.5)*2, (float64(y)/h-0.5)*2
			shade := 1 - 0.05*math.Pow(math.Max(math.Abs(dx), math.Abs(dy)), 3) + 0.018*(grain(x, y)-0.5)
			i := c.img.PixOffset(x, y)
			c.img.Pix[i] = clamp8(float64(paper.R) * shade)
			c.img.Pix[i+1] = clamp8(float64(paper.G) * shade)
			c.img.Pix[i+2] = clamp8(float64(paper.B) * shade)
			c.img.Pix[i+3] = 255
		}
	}
}

// grain is a steady noise from 0 to 1 at a pixel.
func grain(x, y int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263
	h = (h ^ h>>13) * 1274126177
	return float64(h^h>>16) / float64(math.MaxUint32)
}

func clamp8(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v))) }

// dot is a round dot of radius r at x, y; its edge is soft over a pixel of
// the drawing.
func (c *canvas) dot(x, y, r float64, col color.RGBA, a float64) {
	x, y, r = x*certScale, y*certScale, r*certScale
	for py := int(y - r - 1); py <= int(y+r+1); py++ {
		for px := int(x - r - 1); px <= int(x+r+1); px++ {
			d := math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y)
			if cover := r + 0.5 - d; cover > 0 {
				c.blend(px, py, col, a*math.Min(cover, 1))
			}
		}
	}
}

// line draws through points with a pen width wide. Each pixel takes the
// stroke once, at the most any of its stamped dots covers it, so a faint
// stroke stays even where its dots overlap.
func (c *canvas) line(points []point, width float64, col color.RGBA, a float64) {
	if c.cover == nil {
		c.cover = make([]float32, len(c.img.Pix)/4)
	}
	r := width / 2 * certScale
	step := math.Max(r*0.5, 0.35)
	stride := c.img.Rect.Dx()
	for i := 1; i < len(points); i++ {
		p, q := points[i-1], points[i]
		px, py, qx, qy := p.x*certScale, p.y*certScale, q.x*certScale, q.y*certScale
		n := max(int(math.Ceil(math.Hypot(qx-px, qy-py)/step)), 1)
		for k := 0; k <= n; k++ {
			t := float64(k) / float64(n)
			x, y := px+(qx-px)*t, py+(qy-py)*t
			for sy := int(y - r - 1); sy <= int(y+r+1); sy++ {
				for sx := int(x - r - 1); sx <= int(x+r+1); sx++ {
					if !image.Pt(sx, sy).In(c.img.Rect) {
						continue
					}
					v := float32(math.Min(r+0.5-math.Hypot(float64(sx)+0.5-x, float64(sy)+0.5-y), 1))
					at := sy*stride + sx
					if v > c.cover[at] {
						if c.cover[at] == 0 {
							c.touched = append(c.touched, int32(at))
						}
						c.cover[at] = v
					}
				}
			}
		}
	}
	for _, at := range c.touched {
		c.blend(int(at)%stride, int(at)/stride, col, a*float64(c.cover[at]))
		c.cover[at] = 0
	}
	c.touched = c.touched[:0]
}

// rule is a straight line from p to q.
func (c *canvas) rule(p, q point, width float64, col color.RGBA) {
	c.line([]point{p, q}, width, col, 1)
}

// frame is a rectangle's outline inset from the page's edges.
func (c *canvas) frame(inset, width float64, col color.RGBA) {
	a, b := point{inset, inset}, point{certW - inset, certH - inset}
	c.rule(a, point{b.x, a.y}, width, col)
	c.rule(point{b.x, a.y}, b, width, col)
	c.rule(b, point{a.x, b.y}, width, col)
	c.rule(point{a.x, b.y}, a, width, col)
}

// border draws the band of waves, its rules, the corner rosettes and the
// fine frame inside.
func (c *canvas) border(award Award) {
	mid := borderMargin + borderBand/2
	amp := borderBand/2 - 7
	start, end := borderMargin+borderBand, 0.0
	sides := []struct {
		length float64
		at     func(s, off float64) point
	}{
		{certW, func(s, off float64) point { return point{s, mid + off} }},
		{certW, func(s, off float64) point { return point{s, certH - mid + off} }},
		{certH, func(s, off float64) point { return point{mid + off, s} }},
		{certH, func(s, off float64) point { return point{certW - mid + off, s} }},
	}
	for _, side := range sides {
		end = side.length - borderMargin - borderBand
		for k := 0; k < 8; k++ {
			phase := float64(k) * math.Pi / 4
			var points []point
			for s := start; s <= end; s += 1.5 {
				w := 2 * math.Pi * s / 34
				off := amp * (0.62*math.Sin(w+phase) + 0.38*math.Sin(2.5*w-phase))
				points = append(points, side.at(s, off))
			}
			c.line(points, 1.1, award.dark, 0.75)
		}
	}
	c.frame(borderMargin, 3, award.dark)
	c.frame(borderMargin+borderBand, 3, award.dark)
	c.frame(borderMargin+6, 1, award.dark)
	c.frame(borderMargin+borderBand-6, 1, award.dark)
	c.frame(borderInner, 1.4, award.metal)
	for _, corner := range []point{{mid, mid}, {certW - mid, mid}, {mid, certH - mid}, {certW - mid, certH - mid}} {
		c.rosette(corner, award)
	}
}

// rosette is a corner's square of paper with a flower of interlaced
// petals in it.
func (c *canvas) rosette(at point, award Award) {
	half := borderBand/2 - 6
	for y := at.y - half; y <= at.y+half; y += 0.5 {
		c.line([]point{{at.x - half, y}, {at.x + half, y}}, 0.6, paper, 1)
	}
	r := half - 3
	for j := 0; j < 12; j++ {
		turn := float64(j) * math.Pi / 6
		var points []point
		for t := 0.0; t <= 2*math.Pi+0.01; t += 0.05 {
			px, py := r*0.5+r*0.5*math.Cos(t), r*0.2*math.Sin(t)
			points = append(points, point{at.x + px*math.Cos(turn) - py*math.Sin(turn), at.y + px*math.Sin(turn) + py*math.Cos(turn)})
		}
		c.line(points, 0.9, award.dark, 0.8)
	}
	c.dot(at.x, at.y, 3.2, award.metal, 1)
}

// watermark is a large faint rosette behind the words.
func (c *canvas) watermark(award Award) {
	at, r := point{certW / 2, certH/2 + 30}, 330.0
	for j := 0; j < 48; j++ {
		turn := float64(j) * math.Pi / 24
		var points []point
		for t := 0.0; t <= 2*math.Pi+0.01; t += 0.02 {
			px, py := r*0.2+r*0.4*(1+math.Cos(t)), r*0.16*math.Sin(t)
			points = append(points, point{at.x + px*math.Cos(turn) - py*math.Sin(turn), at.y + px*math.Sin(turn) + py*math.Cos(turn)})
		}
		c.line(points, 1, award.metal, 0.07)
	}
}

// face is the named font at a size in the page's pixels.
func (c *canvas) face(name string, size float64) font.Face {
	face, err := opentype.NewFace(c.fonts[name], &opentype.FaceOptions{Size: size * certScale, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(fmt.Sprintf("farosat: a %s face: %v", name, err)) // the fonts are built in and parsed
	}
	return face
}

// text is words set in a face; spacing is added between letters.
type text struct {
	face    font.Face
	spacing float64
}

// width is how wide words are set, in the page's pixels.
func (t text) width(words string) float64 {
	var w fixed.Int26_6
	n := 0
	for _, r := range words {
		advance, _ := t.face.GlyphAdvance(r)
		w += advance
		n++
	}
	return float64(w)/64/certScale + t.spacing*float64(max(n-1, 0))
}

// centre sets words centred on x with their baseline at y.
func (c *canvas) centre(t text, words string, x, y float64, col color.RGBA) {
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(col), Face: t.face}
	pen := (x - t.width(words)/2) * certScale
	for _, r := range words {
		d.Dot = fixed.Point26_6{X: fixed.Int26_6(pen * 64), Y: fixed.Int26_6(y * certScale * 64)}
		d.DrawString(string(r))
		advance, _ := t.face.GlyphAdvance(r)
		pen += float64(advance)/64 + t.spacing*certScale
	}
}

// words sets the certificate's text: whose it is, its rank, the holder,
// why, its note, the signature and the day.
func (c *canvas) words(award Award, name string, day time.Time) {
	const middle = certW / 2
	c.centre(text{c.face("smallcaps", 24), 4}, "MARIA · FAROSAT AKADEMIYASI", middle, 205, greyInk)
	c.centre(text{c.face("bold", 104), 6}, "FAROSAT", middle, 318, ink)
	c.centre(text{c.face("bold", 54), 5}, "SERTIFIKATI", middle, 392, ink)
	c.ornament(middle, 432, award)
	c.centre(text{c.face("smallcaps", 38), 5}, strings.ToUpper(award.Name)+" DARAJA", middle, 495, award.dark)
	c.centre(text{c.face("italic", 25), 0}, "Ushbu sertifikat egasi", middle, 562, greyInk)
	holder := text{c.face("bold", 76), 1}
	shown := Printable(holder.face, name)
	for size := 76.0; holder.width(shown) > 1000 && size > 30; size -= 4 {
		holder = text{c.face("bold", size), 1}
	}
	c.centre(holder, shown, middle, 650, ink)
	c.rule(point{middle - 380, 676}, point{middle + 380, 676}, 1.2, ruleGrey)
	c.centre(text{c.face("italic", 26), 0}, fmt.Sprintf("farosati %s grammga yetgani uchun taqdirlanadi.", GramsText(award.Grams)), middle, 722, greyInk)
	note := text{c.face("regular", 26), 0}
	for i, l := range wrap(note, award.Note, 780) {
		c.centre(note, l, middle, 784+float64(i)*36, ink)
	}
	c.centre(text{c.face("bolditalic", 54), 0}, "Maria", 380, 924, signInk)
	c.rule(point{250, 944}, point{510, 944}, 1.4, ruleGrey)
	c.centre(text{c.face("smallcaps", 22), 2}, "Farosat raisi", 380, 974, greyInk)
	c.centre(text{c.face("italic", 22), 0}, "Berilgan sana: "+day.Format("02.01.2006"), middle, 974, greyInk)
}

// ornament is a short rule with a diamond in its middle.
func (c *canvas) ornament(x, y float64, award Award) {
	c.rule(point{x - 150, y}, point{x - 16, y}, 1.4, award.dark)
	c.rule(point{x + 16, y}, point{x + 150, y}, 1.4, award.dark)
	for d := 0.0; d <= 9; d += 0.5 {
		c.rule(point{x - 9 + d, y - d}, point{x + 9 - d, y - d}, 1, award.metal)
		c.rule(point{x - 9 + d, y + d}, point{x + 9 - d, y + d}, 1, award.metal)
	}
}

// wrap breaks words into lines no wider than width.
func wrap(t text, words string, width float64) []string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(words) {
		next := strings.TrimSpace(line + " " + w)
		if line != "" && t.width(next) > width {
			lines = append(lines, line)
			next = w
		}
		line = next
	}
	return append(lines, line)
}

// smallCaps turns the small capital letters some names are written in,
// such as ᴀᴢɪᴢʙᴇᴋ, into capitals: Unicode gives them no plain form.
var smallCaps = strings.NewReplacer(
	"ᴀ", "A", "ʙ", "B", "ᴄ", "C", "ᴅ", "D", "ᴇ", "E", "ꜰ", "F", "ɢ", "G",
	"ʜ", "H", "ɪ", "I", "ᴊ", "J", "ᴋ", "K", "ʟ", "L", "ᴍ", "M", "ɴ", "N",
	"ᴏ", "O", "ᴘ", "P", "ʀ", "R", "ꜱ", "S", "ᴛ", "T", "ᴜ", "U", "ᴠ", "V",
	"ᴡ", "W", "ʏ", "Y", "ᴢ", "Z",
)

// Printable is name as the face can draw it: letters styled with Unicode's
// look-alikes, such as 𝑄𝑢𝑟𝑏𝑜𝑛𝑜𝑣, 𝐀𝐥𝐢 or ᴀᴢɪᴢ, made plain, what it still cannot
// draw left out, such as emoji, and its spaces made single; a name with
// nothing left reads "Farosat egasi".
func Printable(face font.Face, name string) string {
	var b strings.Builder
	for _, r := range norm.NFKC.String(smallCaps.Replace(name)) {
		if unicode.IsSpace(r) {
			b.WriteRune(' ')
			continue
		}
		if _, ok := face.GlyphAdvance(r); ok && unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}
	shown := strings.Join(strings.Fields(b.String()), " ")
	if shown == "" {
		return "Farosat egasi"
	}
	return shown
}

// seal is the award's metal seal, its edge cut in teeth, with the grams it
// stands for.
func (c *canvas) seal(award Award) {
	at, radius := point{1272, 872}, 106.0
	for r := radius + 10; r > 0; r -= 1 {
		c.ringShadow(point{at.x + 4, at.y + 7}, r, 0.012)
	}
	cx, cy, R := at.x*certScale, at.y*certScale, radius*certScale
	for py := int(cy - R - 2); py <= int(cy+R+2); py++ {
		for px := int(cx - R - 2); px <= int(cx+R+2); px++ {
			dx, dy := float64(px)+0.5-cx, float64(py)+0.5-cy
			d, angle := math.Hypot(dx, dy), math.Atan2(dy, dx)
			edge := R * (0.965 + 0.035*math.Cos(48*angle))
			cover := edge + 0.5 - d
			if cover <= 0 {
				continue
			}
			sheen := 0.5 + 0.5*math.Cos(2*angle-0.8)
			if d < R*0.8 {
				sheen = 0.5 + 0.5*math.Cos(2*angle+2.2)
			}
			col := mixRGB(award.dark, award.light, 0.25+0.6*sheen)
			if ring := math.Abs(d - R*0.82); ring < R*0.018 {
				col = mixRGB(col, award.dark, 0.7)
			}
			c.blend(px, py, col, math.Min(cover, 1))
		}
	}
	c.centre(text{c.face("smallcaps", 19), 3}, "FAROSAT", at.x, at.y-34, award.dark)
	grams := text{c.face("bold", 44), 0}
	for size := 44.0; grams.width(GramsText(award.Grams)) > 150; size -= 3 {
		grams = text{c.face("bold", size), 0}
	}
	c.centre(grams, GramsText(award.Grams), at.x+0.6, at.y+18.8, award.light)
	c.centre(grams, GramsText(award.Grams), at.x, at.y+18, award.dark)
	c.centre(text{c.face("smallcaps", 19), 3}, "GRAM", at.x, at.y+50, award.dark)
}

// ringShadow darkens a ring of radius r a little, to lay a soft shadow.
func (c *canvas) ringShadow(at point, r, a float64) {
	for t := 0.0; t < 2*math.Pi; t += 0.6 / r {
		c.blend(int((at.x+r*math.Cos(t))*certScale), int((at.y+r*math.Sin(t))*certScale), rgb(60, 50, 40), a)
	}
}

func mixRGB(a, b color.RGBA, t float64) color.RGBA {
	t = math.Max(0, math.Min(1, t))
	return color.RGBA{
		uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t), 255}
}
