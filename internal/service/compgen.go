package service

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

var (
	colBg       = color.RGBA{248, 250, 252, 255}
	colWire     = color.RGBA{148, 163, 184, 255}
	colResBody  = color.RGBA{218, 184, 130, 255}
	colCapBody  = color.RGBA{217, 119, 6, 255}
	colElecBody = color.RGBA{30, 41, 59, 255}
	colICBody   = color.RGBA{31, 35, 40, 255}
	colGold     = color.RGBA{212, 175, 55, 255}
	colSilver   = color.RGBA{192, 192, 192, 255}
	colBlack    = color.RGBA{20, 20, 20, 255}
	colWhite    = color.RGBA{255, 255, 255, 255}
)

var eiaColors = []color.RGBA{
	{20, 20, 20, 255},    // 0 black
	{120, 66, 18, 255},   // 1 brown
	{220, 38, 38, 255},   // 2 red
	{249, 115, 22, 255},  // 3 orange
	{234, 179, 8, 255},   // 4 yellow
	{22, 163, 74, 255},   // 5 green
	{37, 99, 235, 255},   // 6 blue
	{147, 51, 234, 255},  // 7 violet
	{107, 114, 128, 255}, // 8 grey
	{245, 245, 245, 255}, // 9 white
}

// DetectComponentKind infers a component visual kind from item name/category.
func DetectComponentKind(name, category string) string {
	s := strings.ToLower(name + " " + category)
	switch {
	case strings.Contains(s, "resistor") || strings.Contains(s, "ohm"):
		return "resistor"
	case strings.Contains(s, "capacitor") || strings.Contains(s, "uf") || strings.Contains(s, "nf") || strings.Contains(s, "pf"):
		return "capacitor"
	case strings.Contains(s, "led"):
		return "led"
	case strings.Contains(s, "diode") || strings.Contains(s, "1n4") || strings.Contains(s, "schottky") || strings.Contains(s, "zener"):
		return "diode"
	case strings.Contains(s, "inductor") || strings.Contains(s, "choke") || strings.Contains(s, "coil"):
		return "inductor"
	case strings.Contains(s, "mosfet") || strings.Contains(s, "transistor") || strings.Contains(s, "bjt") || strings.Contains(s, "2n2222") || strings.Contains(s, "irf"):
		return "transistor"
	case strings.Contains(s, "switch") || strings.Contains(s, "button") || strings.Contains(s, "tact"):
		return "switch"
	case strings.Contains(s, "connector") || strings.Contains(s, "header") || strings.Contains(s, "jst") || strings.Contains(s, "usb"):
		return "connector"
	default:
		return "ic"
	}
}

// GenerateComponentPNG renders a crisp 320x240 PNG illustration for a component.
func GenerateComponentPNG(kind, name, subtitle string) ([]byte, error) {
	const w, h = 320, 240
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{colBg}, image.Point{}, draw.Src)

	if kind == "" {
		kind = DetectComponentKind(name, subtitle)
	}

	switch kind {
	case "resistor":
		drawResistor(img, name)
	case "capacitor":
		drawCapacitor(img, name)
	case "diode":
		drawDiode(img)
	case "led":
		drawLED(img, name)
	case "inductor":
		drawInductor(img)
	case "transistor":
		drawTransistor(img)
	case "switch":
		drawSwitch(img)
	case "connector":
		drawConnector(img)
	default:
		drawIC(img, name)
	}

	// Footer label
	label := truncateStr(name, 36)
	drawCenteredText(img, w/2, 218, label, colBlack)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawResistor(img *image.RGBA, name string) {
	// Leads
	fillRect(img, 30, 96, 290, 104, colWire)
	// Axial body
	fillRect(img, 85, 74, 235, 126, colResBody)
	fillRect(img, 80, 70, 102, 130, colResBody)
	fillRect(img, 218, 70, 240, 130, colResBody)

	b1, b2, mult, tol := resistorBands(name)
	fillRect(img, 108, 74, 120, 126, b1)
	fillRect(img, 132, 74, 144, 126, b2)
	fillRect(img, 156, 74, 168, 126, mult)
	fillRect(img, 200, 74, 212, 126, tol)
}

func resistorBands(name string) (color.RGBA, color.RGBA, color.RGBA, color.RGBA) {
	re := regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(k|m|r|ohm|Ω)?`)
	m := re.FindStringSubmatch(name)
	if len(m) < 2 {
		return eiaColors[1], eiaColors[0], eiaColors[2], colGold // 1k default
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || val <= 0 {
		return eiaColors[1], eiaColors[0], eiaColors[2], colGold
	}
	unit := strings.ToLower(m[2])
	switch unit {
	case "k":
		val *= 1000
	case "m":
		val *= 1000000
	}
	if val < 1 {
		return eiaColors[1], eiaColors[0], colGold, colGold
	}
	exp := int(math.Floor(math.Log10(val))) - 1
	sig := int(math.Round(val / math.Pow10(exp)))
	if sig >= 100 {
		sig /= 10
		exp++
	}
	d1 := (sig / 10) % 10
	d2 := sig % 10
	if exp < 0 {
		return eiaColors[d1], eiaColors[d2], colGold, colGold
	}
	if exp > 7 {
		exp = 7
	}
	return eiaColors[d1], eiaColors[d2], eiaColors[exp], colGold
}

func drawCapacitor(img *image.RGBA, name string) {
	s := strings.ToLower(name)
	if strings.Contains(s, "electrolytic") || strings.Contains(s, "uf") {
		// Radial electrolytic can
		fillRect(img, 136, 135, 144, 185, colWire)
		fillRect(img, 176, 135, 184, 185, colWire)
		fillRect(img, 118, 45, 202, 140, colElecBody)
		fillRect(img, 124, 45, 196, 53, colSilver)
		fillRect(img, 182, 53, 198, 140, colSilver) // negative stripe
		drawCenteredText(img, 150, 96, "-", colWhite)
	} else {
		// Ceramic disc
		fillRect(img, 136, 120, 144, 180, colWire)
		fillRect(img, 176, 120, 184, 180, colWire)
		fillCircle(img, 160, 88, 42, colCapBody)
	}
}

func drawDiode(img *image.RGBA) {
	fillRect(img, 30, 96, 290, 104, colWire)
	fillRect(img, 96, 74, 224, 126, colBlack)
	fillRect(img, 194, 74, 212, 126, colSilver) // cathode band
}

func drawLED(img *image.RGBA, name string) {
	s := strings.ToLower(name)
	col := color.RGBA{220, 38, 38, 255}
	switch {
	case strings.Contains(s, "green"):
		col = color.RGBA{22, 163, 74, 255}
	case strings.Contains(s, "blue"):
		col = color.RGBA{37, 99, 235, 255}
	case strings.Contains(s, "yellow") || strings.Contains(s, "amber"):
		col = color.RGBA{234, 179, 8, 255}
	case strings.Contains(s, "white"):
		col = color.RGBA{226, 232, 240, 255}
	}
	fillRect(img, 138, 128, 145, 185, colWire)
	fillRect(img, 175, 128, 182, 172, colWire)
	fillCircle(img, 160, 82, 34, col)
	fillRect(img, 126, 82, 194, 124, col)
	fillRect(img, 120, 122, 200, 132, col)
}

func drawInductor(img *image.RGBA) {
	fillRect(img, 30, 96, 290, 104, colWire)
	for i := 0; i < 4; i++ {
		cx := 112 + i*32
		fillCircle(img, cx, 96, 18, color.RGBA{180, 83, 9, 255})
		fillCircle(img, cx, 96, 8, colBg)
	}
}

func drawTransistor(img *image.RGBA) {
	// TO-92 / TO-220 silhouette
	fillRect(img, 130, 124, 137, 182, colWire)
	fillRect(img, 156, 124, 163, 182, colWire)
	fillRect(img, 182, 124, 189, 182, colWire)
	fillRect(img, 122, 54, 198, 124, colICBody)
	fillRect(img, 122, 46, 198, 60, colSilver)
	fillCircle(img, 160, 53, 5, colBg)
}

func drawSwitch(img *image.RGBA) {
	fillRect(img, 100, 118, 114, 150, colWire)
	fillRect(img, 206, 118, 220, 150, colWire)
	fillRect(img, 110, 72, 210, 128, colSilver)
	fillRect(img, 136, 48, 184, 76, colBlack)
}

func drawConnector(img *image.RGBA) {
	fillRect(img, 76, 70, 244, 124, colBlack)
	for i := 0; i < 6; i++ {
		px := 94 + i*25
		fillRect(img, px, 124, px+6, 165, colGold)
	}
}

func drawIC(img *image.RGBA, name string) {
	// DIP / QFN chip
	for i := 0; i < 6; i++ {
		px := 96 + i*24
		fillRect(img, px, 46, px+8, 66, colSilver)
		fillRect(img, px, 144, px+8, 164, colSilver)
	}
	fillRect(img, 84, 62, 236, 148, colICBody)
	fillCircle(img, 100, 78, 5, colSilver) // pin 1 dot
	drawCenteredText(img, 160, 110, truncateStr(name, 16), colWhite)
}

func fillRect(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{c}, image.Point{}, draw.Src)
}

func fillCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r*r {
				img.SetRGBA(cx+dx, cy+dy, c)
			}
		}
	}
}

func drawCenteredText(img *image.RGBA, cx, y int, text string, c color.RGBA) {
	if text == "" {
		return
	}
	x := cx - (len(text)*7)/2
	d := &font.Drawer{
		Dst:  img,
		Src:  &image.Uniform{c},
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}
