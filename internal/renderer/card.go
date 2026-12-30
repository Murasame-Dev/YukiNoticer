package renderer

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type FontFileInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

var allowedFontExts = map[string]bool{
	".ttf": true,
	".otf": true,
	".ttc": true,
}

type cardTheme struct {
	bg          color.RGBA
	cardBg      color.RGBA
	headerBg    color.RGBA
	border      color.RGBA
	titleColor  color.RGBA
	textColor   color.RGBA
	showMacDots bool
	titlePrefix string
}

var themes = map[string]cardTheme{
	"mac-light": {
		bg:          color.RGBA{R: 229, G: 235, B: 245, A: 255},
		cardBg:      color.RGBA{R: 255, G: 255, B: 255, A: 255},
		headerBg:    color.RGBA{R: 248, G: 249, B: 250, A: 255},
		border:      color.RGBA{R: 226, G: 232, B: 240, A: 255},
		titleColor:  color.RGBA{R: 73, G: 80, B: 87, A: 255},
		textColor:   color.RGBA{R: 33, G: 37, B: 41, A: 255},
		showMacDots: true,
	},
	"material-design": {
		bg:         color.RGBA{R: 224, G: 224, B: 224, A: 255},
		cardBg:     color.RGBA{R: 255, G: 255, B: 255, A: 255},
		headerBg:   color.RGBA{R: 98, G: 0, B: 234, A: 255},
		border:     color.RGBA{R: 200, G: 200, B: 200, A: 255},
		titleColor: color.RGBA{R: 255, G: 255, B: 255, A: 255},
		textColor:  color.RGBA{R: 33, G: 33, B: 33, A: 255},
	},
	"shadcn-ui": {
		bg:         color.RGBA{R: 250, G: 250, B: 250, A: 255},
		cardBg:     color.RGBA{R: 255, G: 255, B: 255, A: 255},
		headerBg:   color.RGBA{R: 255, G: 255, B: 255, A: 255},
		border:     color.RGBA{R: 228, G: 228, B: 231, A: 255},
		titleColor: color.RGBA{R: 15, G: 23, B: 42, A: 255},
		textColor:  color.RGBA{R: 51, G: 65, B: 85, A: 255},
	},
	"terminal-dark": {
		bg:          color.RGBA{R: 18, G: 18, B: 18, A: 255},
		cardBg:      color.RGBA{R: 30, G: 30, B: 30, A: 255},
		headerBg:    color.RGBA{R: 45, G: 45, B: 45, A: 255},
		border:      color.RGBA{R: 56, G: 56, B: 56, A: 255},
		titleColor:  color.RGBA{R: 180, G: 180, B: 180, A: 255},
		textColor:   color.RGBA{R: 74, G: 222, B: 128, A: 255},
		titlePrefix: ">_ ",
	},
}

type CardRenderer struct {
	fontsDir string
	mu       sync.Mutex
	cache    map[string]*opentype.Font
}

func NewCardRenderer(fontsDir string) *CardRenderer {
	return &CardRenderer{
		fontsDir: fontsDir,
		cache:    make(map[string]*opentype.Font),
	}
}

func (cr *CardRenderer) ListFonts() []string {
	files := cr.ListFontFiles()
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Name)
	}
	return out
}

func (cr *CardRenderer) ListFontFiles() []FontFileInfo {
	if cr.fontsDir == "" {
		return []FontFileInfo{}
	}
	entries, err := os.ReadDir(cr.fontsDir)
	if err != nil {
		return []FontFileInfo{}
	}
	out := make([]FontFileInfo, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if !allowedFontExts[ext] {
			continue
		}
		var size int64
		if info, err := e.Info(); err == nil {
			size = info.Size()
		}
		out = append(out, FontFileInfo{
			Name: e.Name(),
			Size: size,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func sanitizeFontFilename(raw string) (string, error) {
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." {
		return "", errors.New("invalid font filename")
	}
	ext := strings.ToLower(filepath.Ext(base))
	if !allowedFontExts[ext] {
		return "", fmt.Errorf("unsupported font extension %q (allowed: .ttf, .otf, .ttc)", ext)
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	var b strings.Builder
	for _, r := range stem {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' || unicode.Is(unicode.Han, r) {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	cleanStem := strings.Trim(b.String(), "._- ")
	if cleanStem == "" {
		return "", errors.New("invalid font filename")
	}
	return cleanStem + ext, nil
}

func (cr *CardRenderer) SaveFont(filename string, raw []byte) (FontFileInfo, error) {
	if cr.fontsDir == "" {
		return FontFileInfo{}, errors.New("fonts directory is not configured")
	}
	cleanName, err := sanitizeFontFilename(filename)
	if err != nil {
		return FontFileInfo{}, err
	}
	if len(raw) == 0 {
		return FontFileInfo{}, errors.New("font file is empty")
	}
	// Validate binary is a real TTF/OTF/TTC font before writing to disk
	col, err := opentype.ParseCollection(raw)
	if err != nil || col.NumFonts() == 0 {
		return FontFileInfo{}, fmt.Errorf("invalid font file: %w", err)
	}
	parsed, err := col.Font(0)
	if err != nil {
		return FontFileInfo{}, fmt.Errorf("failed to parse font face: %w", err)
	}

	if err := os.MkdirAll(cr.fontsDir, 0o755); err != nil {
		return FontFileInfo{}, err
	}
	full := filepath.Join(cr.fontsDir, cleanName)
	if err := os.WriteFile(full, raw, 0o644); err != nil {
		return FontFileInfo{}, err
	}
	cr.mu.Lock()
	cr.cache[full] = parsed
	cr.mu.Unlock()

	return FontFileInfo{
		Name: cleanName,
		Size: int64(len(raw)),
	}, nil
}

func (cr *CardRenderer) DeleteFont(filename string) error {
	if cr.fontsDir == "" {
		return errors.New("fonts directory is not configured")
	}
	if strings.ContainsAny(filename, `/\`) {
		return errors.New("invalid font filename")
	}
	clean := filepath.Base(strings.TrimSpace(filename))
	if clean == "" || clean == "." || clean == ".." {
		return errors.New("invalid font filename")
	}
	full := filepath.Join(cr.fontsDir, clean)
	if err := os.Remove(full); err != nil {
		return err
	}
	cr.mu.Lock()
	delete(cr.cache, full)
	cr.mu.Unlock()
	return nil
}

func containsNonASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return true
		}
	}
	return false
}

func (cr *CardRenderer) loadFace(fontFile string, size float64) font.Face {
	if fontFile == "" && cr.fontsDir != "" {
		for _, f := range cr.ListFonts() {
			ext := strings.ToLower(filepath.Ext(f))
			if allowedFontExts[ext] {
				fontFile = f
				break
			}
		}
	}
	if fontFile != "" && cr.fontsDir != "" {
		clean := filepath.Base(fontFile)
		full := filepath.Join(cr.fontsDir, clean)
		cr.mu.Lock()
		parsed, ok := cr.cache[full]
		if !ok {
			if raw, err := os.ReadFile(full); err == nil {
				if col, err := opentype.ParseCollection(raw); err == nil && col.NumFonts() > 0 {
					if ft, err := col.Font(0); err == nil {
						parsed = ft
						cr.cache[full] = ft
					}
				}
			}
		}
		cr.mu.Unlock()
		if parsed != nil {
			if face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
				Size:    size,
				DPI:     72,
				Hinting: font.HintingFull,
			}); err == nil {
				return face
			}
		}
	}
	return basicfont.Face7x13
}

func (cr *CardRenderer) RenderPNG(text, styleName, fontEN, fontZH string) ([]byte, error) {
	th, ok := themes[styleName]
	if !ok {
		th = themes["mac-light"]
	}

	selectedFont := fontEN
	if containsNonASCII(text) && fontZH != "" {
		selectedFont = fontZH
	}
	if selectedFont == "" {
		if fontZH != "" {
			selectedFont = fontZH
		} else {
			selectedFont = fontEN
		}
	}

	bodyFace := cr.loadFace(selectedFont, 18)
	titleFace := cr.loadFace(selectedFont, 16)
	defer func() {
		if c, ok := bodyFace.(interface{ Close() error }); ok && bodyFace != basicfont.Face7x13 {
			_ = c.Close()
		}
		if c, ok := titleFace.(interface{ Close() error }); ok && titleFace != basicfont.Face7x13 {
			_ = c.Close()
		}
	}()

	const (
		outerPad   = 32
		cardPadX   = 28
		cardPadY   = 24
		headerH    = 48
		cardWidth  = 720
		lineHeight = 28
	)
	contentWidth := cardWidth - cardPadX*2
	lines := wrapText(text, bodyFace, contentWidth)
	if len(lines) == 0 {
		lines = []string{""}
	}
	cardHeight := headerH + cardPadY*2 + len(lines)*lineHeight
	imgW := cardWidth + outerPad*2
	imgH := cardHeight + outerPad*2

	img := image.NewRGBA(image.Rect(0, 0, imgW, imgH))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: th.bg}, image.Point{}, draw.Src)

	cardRect := image.Rect(outerPad, outerPad, outerPad+cardWidth, outerPad+cardHeight)
	draw.Draw(img, cardRect, &image.Uniform{C: th.cardBg}, image.Point{}, draw.Src)

	headerRect := image.Rect(outerPad, outerPad, outerPad+cardWidth, outerPad+headerH)
	draw.Draw(img, headerRect, &image.Uniform{C: th.headerBg}, image.Point{}, draw.Src)

	// Borders
	drawBorder(img, cardRect, th.border)
	drawHLine(img, outerPad, outerPad+cardWidth, outerPad+headerH, th.border)

	titleX := outerPad + cardPadX
	if th.showMacDots {
		drawCircle(img, outerPad+24, outerPad+headerH/2, 6, color.RGBA{R: 255, G: 95, B: 86, A: 255})
		drawCircle(img, outerPad+44, outerPad+headerH/2, 6, color.RGBA{R: 255, G: 189, B: 46, A: 255})
		drawCircle(img, outerPad+64, outerPad+headerH/2, 6, color.RGBA{R: 39, G: 201, B: 63, A: 255})
		titleX = outerPad + 86
	}

	title := th.titlePrefix + "YukiNoticer Notification"
	dTitle := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(th.titleColor),
		Face: titleFace,
		Dot:  fixed.P(titleX, outerPad+headerH/2+6),
	}
	dTitle.DrawString(title)

	dBody := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(th.textColor),
		Face: bodyFace,
	}
	startY := outerPad + headerH + cardPadY + 18
	for i, line := range lines {
		dBody.Dot = fixed.P(outerPad+cardPadX, startY+i*lineHeight)
		dBody.DrawString(line)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func wrapText(text string, face font.Face, maxWidth int) []string {
	var out []string
	maxW := fixed.I(maxWidth)
	for _, rawLine := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if rawLine == "" {
			out = append(out, "")
			continue
		}
		var cur strings.Builder
		for _, r := range rawLine {
			next := cur.String() + string(r)
			if cur.Len() > 0 && font.MeasureString(face, next) > maxW {
				out = append(out, cur.String())
				cur.Reset()
			}
			cur.WriteRune(r)
		}
		if cur.Len() > 0 {
			out = append(out, cur.String())
		}
	}
	return out
}

func drawBorder(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	drawHLine(img, r.Min.X, r.Max.X, r.Min.Y, c)
	drawHLine(img, r.Min.X, r.Max.X, r.Max.Y-1, c)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		img.SetRGBA(r.Min.X, y, c)
		img.SetRGBA(r.Max.X-1, y, c)
	}
}

func drawHLine(img *image.RGBA, x0, x1, y int, c color.RGBA) {
	for x := x0; x < x1; x++ {
		img.SetRGBA(x, y, c)
	}
}

func drawCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	r2 := r * r
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r2 {
				img.SetRGBA(cx+dx, cy+dy, c)
			}
		}
	}
}
