package fb

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"sync"

	"github.com/skip2/go-qrcode"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// FontBank caches parsed OpenType fonts and faces at requested sizes.
type FontBank struct {
	mu      sync.Mutex
	regular *opentype.Font
	bold    *opentype.Font
	mono    *opentype.Font
	cjk     *opentype.Font
	cjkBold *opentype.Font
	faces   map[string]font.Face
}

func loadFirstFont(paths []string) *opentype.Font {
	for _, p := range paths {
		if data, err := os.ReadFile(p); err == nil {
			if f, err := opentype.Parse(data); err == nil {
				return f
			}
			if col, err := opentype.ParseCollection(data); err == nil && col.NumFonts() > 0 {
				if f, err := col.Font(0); err == nil {
					return f
				}
			}
		}
	}
	return nil
}

func NewFontBank() *FontBank {
	fb := &FontBank{faces: make(map[string]font.Face)}
	fb.regular, _ = opentype.Parse(goregular.TTF)
	fb.bold, _ = opentype.Parse(gobold.TTF)
	fb.mono, _ = opentype.Parse(gomono.TTF)

	// Optional CJK system font fallback for Chinese UI & notifications
	fb.cjk = loadFirstFont([]string{
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
		"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
	})
	fb.cjkBold = loadFirstFont([]string{
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
	})
	return fb
}

// HasCJK reports whether a system CJK font was loaded.
func (b *FontBank) HasCJK() bool {
	return b.cjk != nil || b.cjkBold != nil
}

func (b *FontBank) Face(style string, size float64) font.Face {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := fmt.Sprintf("%s:%.0f", style, size)
	if f, ok := b.faces[key]; ok {
		return f
	}
	var otf *opentype.Font
	switch style {
	case "bold":
		otf = b.bold
	case "mono":
		otf = b.mono
	case "cjk":
		if b.cjk != nil {
			otf = b.cjk
		} else {
			otf = b.regular
		}
	case "cjk-bold":
		if b.cjkBold != nil {
			otf = b.cjkBold
		} else if b.cjk != nil {
			otf = b.cjk
		} else {
			otf = b.bold
		}
	default:
		otf = b.regular
	}
	face, _ := opentype.NewFace(otf, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	b.faces[key] = face
	return face
}

// Clear fills the entire canvas with a solid color (pure black for AMOLED).
func Clear(img *image.RGBA, c color.RGBA) {
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
}

// FillRect fills an axis-aligned rectangle.
func FillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	r := image.Rect(x, y, x+w, y+h).Intersect(img.Bounds())
	if r.Empty() {
		return
	}
	if c.A == 255 {
		draw.Draw(img, r, &image.Uniform{c}, image.Point{}, draw.Src)
	} else {
		draw.Draw(img, r, &image.Uniform{c}, image.Point{}, draw.Over)
	}
}

// FillRoundRect draws a filled rounded rectangle.
func FillRoundRect(img *image.RGBA, x, y, w, h, rad int, c color.RGBA) {
	if rad <= 0 {
		FillRect(img, x, y, w, h, c)
		return
	}
	if rad*2 > w {
		rad = w / 2
	}
	if rad*2 > h {
		rad = h / 2
	}
	FillRect(img, x+rad, y, w-2*rad, h, c)
	FillRect(img, x, y+rad, rad, h-2*rad, c)
	FillRect(img, x+w-rad, y+rad, rad, h-2*rad, c)

	r2 := float64(rad * rad)
	for dy := 0; dy < rad; dy++ {
		for dx := 0; dx < rad; dx++ {
			fx := float64(rad - dx - 1)
			fy := float64(rad - dy - 1)
			if fx*fx+fy*fy <= r2 {
				img.SetRGBA(x+dx, y+dy, c)
				img.SetRGBA(x+w-1-dx, y+dy, c)
				img.SetRGBA(x+dx, y+h-1-dy, c)
				img.SetRGBA(x+w-1-dx, y+h-1-dy, c)
			}
		}
	}
}

// StrokeRoundRect draws a 2px border rounded rectangle.
func StrokeRoundRect(img *image.RGBA, x, y, w, h, rad, thick int, c color.RGBA) {
	FillRect(img, x+rad, y, w-2*rad, thick, c)
	FillRect(img, x+rad, y+h-thick, w-2*rad, thick, c)
	FillRect(img, x, y+rad, thick, h-2*rad, c)
	FillRect(img, x+w-thick, y+rad, thick, h-2*rad, c)

	outer2 := float64(rad * rad)
	inner := rad - thick
	if inner < 0 {
		inner = 0
	}
	inner2 := float64(inner * inner)
	for dy := 0; dy < rad; dy++ {
		for dx := 0; dx < rad; dx++ {
			fx := float64(rad - dx - 1)
			fy := float64(rad - dy - 1)
			d2 := fx*fx + fy*fy
			if d2 <= outer2 && d2 >= inner2 {
				img.SetRGBA(x+dx, y+dy, c)
				img.SetRGBA(x+w-1-dx, y+dy, c)
				img.SetRGBA(x+dx, y+h-1-dy, c)
				img.SetRGBA(x+w-1-dx, y+h-1-dy, c)
			}
		}
	}
}

// DrawProgressBar draws a sleek rounded progress bar.
func DrawProgressBar(img *image.RGBA, x, y, w, h int, pct float64, bg, fg color.RGBA) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	rad := h / 2
	FillRoundRect(img, x, y, w, h, rad, bg)
	fw := int(math.Round(float64(w) * pct / 100.0))
	if fw > 0 {
		if fw < h {
			fw = h
		}
		FillRoundRect(img, x, y, fw, h, rad, fg)
	}
}

// DrawLine draws a thick line segment between (x0,y0) and (x1,y1).
func DrawLine(img *image.RGBA, x0, y0, x1, y1, thick int, c color.RGBA) {
	dx := x1 - x0
	dy := y1 - y0
	steps := int(math.Max(math.Abs(float64(dx)), math.Abs(float64(dy))))
	if steps == 0 {
		FillRect(img, x0, y0, thick, thick, c)
		return
	}
	half := thick / 2
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		px := x0 + int(math.Round(float64(dx)*t))
		py := y0 + int(math.Round(float64(dy)*t))
		FillRect(img, px-half, py-half, thick, thick, c)
	}
}

// DrawChart renders a multi-series line chart with grid lines.
func DrawChart(img *image.RGBA, x, y, w, h int, series [][]float64, colors []color.RGBA, maxVal float64) {
	gridCol := color.RGBA{30, 41, 59, 255}
	for i := 0; i <= 4; i++ {
		gy := y + (h*i)/4
		FillRect(img, x, gy, w, 1, gridCol)
	}
	if maxVal <= 0 {
		maxVal = 100
	}
	for si, vals := range series {
		if len(vals) < 2 {
			continue
		}
		col := colors[si%len(colors)]
		stepX := float64(w) / float64(len(vals)-1)
		for i := 1; i < len(vals); i++ {
			v0 := math.Max(0, math.Min(maxVal, vals[i-1]))
			v1 := math.Max(0, math.Min(maxVal, vals[i]))
			px0 := x + int(math.Round(float64(i-1)*stepX))
			py0 := y + h - int(math.Round((v0/maxVal)*float64(h)))
			px1 := x + int(math.Round(float64(i)*stepX))
			py1 := y + h - int(math.Round((v1/maxVal)*float64(h)))
			DrawLine(img, px0, py0, px1, py1, 4, col)
		}
	}
}

// DrawText renders text at (x, baselineY).
func DrawText(img *image.RGBA, face font.Face, x, y int, text string, c color.RGBA) {
	if face == nil || text == "" {
		return
	}
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

// DrawTextRight renders right-aligned text ending at rightX.
func DrawTextRight(img *image.RGBA, face font.Face, rightX, y int, text string, c color.RGBA) {
	if face == nil || text == "" {
		return
	}
	w := font.MeasureString(face, text).Round()
	DrawText(img, face, rightX-w, y, text, c)
}

// DrawTextCenter renders horizontally centered text around centerX.
func DrawTextCenter(img *image.RGBA, face font.Face, centerX, y int, text string, c color.RGBA) {
	if face == nil || text == "" {
		return
	}
	w := font.MeasureString(face, text).Round()
	DrawText(img, face, centerX-w/2, y, text, c)
}

// DrawQRCode generates and renders a crisp white-bordered QR code at (x, y) with pixel size `size`.
func DrawQRCode(img *image.RGBA, x, y, size int, content string) {
	q, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return
	}
	q.DisableBorder = true
	bm := q.Bitmap()
	n := len(bm)
	if n == 0 {
		return
	}
	pad := 16
	FillRoundRect(img, x, y, size, size, 16, color.RGBA{255, 255, 255, 255})
	inner := size - 2*pad
	cell := inner / n
	if cell < 1 {
		cell = 1
	}
	ox := x + (size-cell*n)/2
	oy := y + (size-cell*n)/2
	blk := color.RGBA{10, 12, 16, 255}
	for row := 0; row < n; row++ {
		for col := 0; col < n; col++ {
			if bm[row][col] {
				FillRect(img, ox+col*cell, oy+row*cell, cell, cell, blk)
			}
		}
	}
}
