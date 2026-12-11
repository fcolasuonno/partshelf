package service

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/skip2/go-qrcode"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

type LabelData struct {
	Code     string
	Title    string
	Location string
	Subtitle string
	ScanURL  string
}

type LabelSize struct {
	Key    string
	Width  float64 // mm
	Height float64 // mm
}

var LabelSizes = map[string]LabelSize{
	"50x30": {Key: "50x30", Width: 50, Height: 30},
	"40x20": {Key: "40x20", Width: 40, Height: 20},
	"25x25": {Key: "25x25", Width: 25, Height: 25},
}

func ParseLabelSize(size string) LabelSize {
	if s, ok := LabelSizes[strings.ToLower(strings.TrimSpace(size))]; ok {
		return s
	}
	return LabelSizes["50x30"]
}

type LabelService struct {
	baseURL string
}

func NewLabelService(baseURL string) *LabelService {
	return &LabelService{baseURL: strings.TrimRight(baseURL, "/")}
}

func (s *LabelService) ScanURL(code string) string {
	return fmt.Sprintf("%s/l/%s", s.baseURL, code)
}

func (s *LabelService) RenderSingle(data LabelData, sizeKey, format string) ([]byte, string, error) {
	if data.ScanURL == "" {
		data.ScanURL = s.ScanURL(data.Code)
	}
	sz := ParseLabelSize(sizeKey)
	if strings.EqualFold(format, "png") {
		b, err := renderLabelPNG(data, sz)
		return b, "image/png", err
	}
	b, err := renderLabelPDF([]LabelData{data}, sz, false)
	return b, "application/pdf", err
}

func (s *LabelService) RenderBatchPDF(items []LabelData, sizeKey string) ([]byte, error) {
	for i := range items {
		if items[i].ScanURL == "" {
			items[i].ScanURL = s.ScanURL(items[i].Code)
		}
	}
	sz := ParseLabelSize(sizeKey)
	return renderLabelPDF(items, sz, true)
}

func renderLabelPNG(data LabelData, sz LabelSize) ([]byte, error) {
	// ~12 px/mm (~300 DPI thermal friendly)
	const pxPerMM = 12
	w := int(sz.Width * pxPerMM)
	h := int(sz.Height * pxPerMM)

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)

	// Border
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.Black)
		img.Set(x, h-1, color.Black)
	}
	for y := 0; y < h; y++ {
		img.Set(0, y, color.Black)
		img.Set(w-1, y, color.Black)
	}

	qrSize := h - 24
	if sz.Key == "25x25" {
		qrSize = int(float64(w) * 0.62)
	}
	if qrSize < 64 {
		qrSize = 64
	}

	qr, err := qrcode.New(data.ScanURL, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	qr.DisableBorder = true
	qrImg := qr.Image(qrSize)

	if sz.Key == "25x25" {
		qrX := (w - qrSize) / 2
		qrY := 12
		draw.Draw(img, image.Rect(qrX, qrY, qrX+qrSize, qrY+qrSize), qrImg, image.Point{}, draw.Over)
		drawTextLine(img, 14, qrY+qrSize+28, truncateStr(data.Code, 18), 2)
		drawTextLine(img, 14, qrY+qrSize+52, truncateStr(data.Title, 24), 1)
	} else {
		qrX := 12
		qrY := (h - qrSize) / 2
		draw.Draw(img, image.Rect(qrX, qrY, qrX+qrSize, qrY+qrSize), qrImg, image.Point{}, draw.Over)

		textX := qrX + qrSize + 14
		maxChars := (w - textX - 10) / 7
		if maxChars < 10 {
			maxChars = 10
		}

		drawTextLine(img, textX, 34, truncateStr(data.Code, maxChars/2+4), 2)
		drawTextLine(img, textX, 66, truncateStr(data.Title, maxChars), 1)
		if data.Location != "" {
			drawTextLine(img, textX, 92, "LOC: "+truncateStr(data.Location, maxChars-5), 1)
		}
		if data.Subtitle != "" {
			drawTextLine(img, textX, 118, truncateStr(data.Subtitle, maxChars), 1)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawTextLine(img *image.RGBA, x, y int, text string, scale int) {
	if text == "" {
		return
	}
	if scale <= 1 {
		d := &font.Drawer{
			Dst:  img,
			Src:  image.Black,
			Face: basicfont.Face7x13,
			Dot:  fixed.P(x, y),
		}
		d.DrawString(text)
		return
	}
	// Render to temp image and scale up cleanly for bold/large header
	tw := len(text)*7 + 4
	th := 16
	tmp := image.NewRGBA(image.Rect(0, 0, tw, th))
	d := &font.Drawer{
		Dst:  tmp,
		Src:  image.Black,
		Face: basicfont.Face7x13,
		Dot:  fixed.P(0, 12),
	}
	d.DrawString(text)
	for sy := 0; sy < th; sy++ {
		for sx := 0; sx < tw; sx++ {
			_, _, _, a := tmp.At(sx, sy).RGBA()
			if a > 0x8000 {
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						px, py := x+sx*scale+dx, y-12*scale+sy*scale+dy
						if px >= 0 && py >= 0 && px < img.Bounds().Dx() && py < img.Bounds().Dy() {
							img.Set(px, py, color.Black)
						}
					}
				}
			}
		}
	}
}

func renderLabelPDF(items []LabelData, sz LabelSize, sheet bool) ([]byte, error) {
	var pdf *fpdf.Fpdf
	if !sheet {
		pdf = fpdf.NewCustom(&fpdf.InitType{
			UnitStr: "mm",
			Size:    fpdf.SizeType{Wd: sz.Width, Ht: sz.Height},
		})
		pdf.SetMargins(0, 0, 0)
		pdf.SetAutoPageBreak(false, 0)
	} else {
		pdf = fpdf.New("P", "mm", "A4", "")
		pdf.SetMargins(10, 10, 10)
		pdf.SetAutoPageBreak(false, 10)
	}

	const a4W = 210.0
	const a4H = 297.0
	margin := 10.0
	gap := 3.0

	cols := 1
	rows := 1
	if sheet {
		cols = int((a4W - 2*margin + gap) / (sz.Width + gap))
		rows = int((a4H - 2*margin + gap) / (sz.Height + gap))
		if cols < 1 {
			cols = 1
		}
		if rows < 1 {
			rows = 1
		}
	}

	perPage := cols * rows
	for idx, item := range items {
		if !sheet || idx%perPage == 0 {
			pdf.AddPage()
		}
		var ox, oy float64
		if sheet {
			slot := idx % perPage
			col := slot % cols
			row := slot / cols
			ox = margin + float64(col)*(sz.Width+gap)
			oy = margin + float64(row)*(sz.Height+gap)
			pdf.SetDrawColor(190, 190, 190)
			pdf.SetLineWidth(0.15)
			pdf.Rect(ox, oy, sz.Width, sz.Height, "D")
		}

		qrPNG, err := qrcode.Encode(item.ScanURL, qrcode.Medium, 256)
		if err != nil {
			return nil, err
		}
		imgName := fmt.Sprintf("qr_%d", idx)
		pdf.RegisterImageOptionsReader(imgName, fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(qrPNG))

		pdf.SetTextColor(0, 0, 0)
		if sz.Key == "25x25" {
			qrDim := sz.Width * 0.60
			qrX := ox + (sz.Width-qrDim)/2
			qrY := oy + 1.5
			pdf.ImageOptions(imgName, qrX, qrY, qrDim, qrDim, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")

			pdf.SetFont("Helvetica", "B", 7.5)
			pdf.SetXY(ox+1, qrY+qrDim+0.8)
			pdf.CellFormat(sz.Width-2, 3.2, truncateStr(item.Code, 16), "", 0, "C", false, 0, "")

			pdf.SetFont("Helvetica", "", 6)
			pdf.SetXY(ox+1, qrY+qrDim+4.0)
			pdf.CellFormat(sz.Width-2, 2.8, truncateStr(item.Title, 20), "", 0, "C", false, 0, "")
		} else {
			pad := 2.0
			qrDim := sz.Height - 2*pad
			if qrDim > sz.Width*0.42 {
				qrDim = sz.Width * 0.42
			}
			qrX := ox + pad
			qrY := oy + (sz.Height-qrDim)/2
			pdf.ImageOptions(imgName, qrX, qrY, qrDim, qrDim, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")

			tx := qrX + qrDim + 2.0
			tw := sz.Width - (tx - ox) - 1.5

			codeSize := 10.0
			bodySize := 7.0
			if sz.Height <= 22 {
				codeSize = 8.5
				bodySize = 6.0
			}

			pdf.SetFont("Helvetica", "B", codeSize)
			pdf.SetXY(tx, oy+2.2)
			pdf.CellFormat(tw, 4.2, truncateStr(item.Code, 16), "", 0, "L", false, 0, "")

			pdf.SetFont("Helvetica", "", bodySize)
			pdf.SetXY(tx, oy+6.8)
			pdf.MultiCell(tw, 3.0, truncateStr(item.Title, 38), "", "L", false)

			if item.Location != "" {
				pdf.SetFont("Helvetica", "B", bodySize-0.5)
				pdf.SetXY(tx, oy+sz.Height-7.5)
				pdf.CellFormat(tw, 3.0, "LOC: "+truncateStr(item.Location, 20), "", 0, "L", false, 0, "")
			}
			if item.Subtitle != "" {
				pdf.SetFont("Helvetica", "", bodySize-0.8)
				pdf.SetXY(tx, oy+sz.Height-4.5)
				pdf.CellFormat(tw, 3.0, truncateStr(item.Subtitle, 24), "", 0, "L", false, 0, "")
			}
		}
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func truncateStr(s string, max int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= max || max <= 3 {
		return s
	}
	return string(runes[:max-1]) + "..."
}
