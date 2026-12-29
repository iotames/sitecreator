package browser

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"sort"
	"strings"
)

// Mask 是对真实动态区域的遮罩。必须记录原因与批准人，未经审查的遮罩无效。
type Mask struct {
	X          int    `json:"x"`
	Y          int    `json:"y"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Selector   string `json:"selector,omitempty"`
	Reason     string `json:"reason"`
	ApprovedBy string `json:"approved_by"`
}

func (m Mask) normalize() (image.Rectangle, bool) {
	x0, y0 := m.X, m.Y
	x1, y1 := m.X+m.Width, m.Y+m.Height
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if x1 <= x0 || y1 <= y0 {
		return image.Rectangle{}, false
	}
	return image.Rect(x0, y0, x1, y1), true
}

// ValidateMasks 要求每个遮罩都有非空原因与批准人，且区域有效。
func ValidateMasks(masks []Mask) error {
	for i, mask := range masks {
		if strings.TrimSpace(mask.Reason) == "" {
			return fmt.Errorf("browser: mask %d requires a review reason", i)
		}
		if strings.TrimSpace(mask.ApprovedBy) == "" {
			return fmt.Errorf("browser: mask %d requires an approver", i)
		}
		if _, ok := mask.normalize(); !ok {
			return fmt.Errorf("browser: mask %d has empty area", i)
		}
	}
	return nil
}

// DiffResult 是像素级对比结果。Ratio 为遮罩外变化像素占比。
type DiffResult struct {
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	TotalPixels   int     `json:"total_pixels"`
	MaskedPixels  int     `json:"masked_pixels"`
	ChangedPixels int     `json:"changed_pixels"`
	Ratio         float64 `json:"ratio"`
	DiffPNG       []byte  `json:"-"`
}

// ComparePNG 对同尺寸两张 PNG 做确定性像素对比，返回变化占比与 Diff 图。
// 遮罩区域不计入变化；遮罩必须通过 ValidateMasks。
func ComparePNG(basePNG, candidatePNG []byte, masks []Mask) (DiffResult, error) {
	if err := ValidateMasks(masks); err != nil {
		return DiffResult{}, err
	}
	base, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		return DiffResult{}, fmt.Errorf("browser: decode baseline png: %w", err)
	}
	candidate, err := png.Decode(bytes.NewReader(candidatePNG))
	if err != nil {
		return DiffResult{}, fmt.Errorf("browser: decode candidate png: %w", err)
	}
	baseBounds := base.Bounds()
	candidateBounds := candidate.Bounds()
	if baseBounds.Dx() != candidateBounds.Dx() || baseBounds.Dy() != candidateBounds.Dy() {
		return DiffResult{}, fmt.Errorf("browser: screenshot size mismatch: baseline %dx%d candidate %dx%d",
			baseBounds.Dx(), baseBounds.Dy(), candidateBounds.Dx(), candidateBounds.Dy())
	}
	width, height := baseBounds.Dx(), baseBounds.Dy()
	rects := make([]image.Rectangle, 0, len(masks))
	for _, mask := range masks {
		if rect, ok := mask.normalize(); ok {
			rects = append(rects, rect)
		}
	}
	diffImage := image.NewRGBA(image.Rect(0, 0, width, height))
	result := DiffResult{Width: width, Height: height, TotalPixels: width * height}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			point := image.Pt(x+baseBounds.Min.X, y+baseBounds.Min.Y)
			if maskedAt(rects, x+baseBounds.Min.X, y+baseBounds.Min.Y) {
				result.MaskedPixels++
				diffImage.SetRGBA(x, y, color.RGBA{R: 0, G: 160, B: 0, A: 255})
				continue
			}
			br, bg, bb, ba := base.At(point.X, point.Y).RGBA()
			cr, cg, cb, ca := candidate.At(point.X, point.Y).RGBA()
			if br != cr || bg != cg || bb != cb || ba != ca {
				result.ChangedPixels++
				diffImage.SetRGBA(x, y, color.RGBA{R: 220, G: 0, B: 0, A: 255})
			} else {
				diffImage.SetRGBA(x, y, color.RGBA{R: 240, G: 240, B: 240, A: 255})
			}
		}
	}
	unmasked := result.TotalPixels - result.MaskedPixels
	if unmasked > 0 {
		result.Ratio = float64(result.ChangedPixels) / float64(unmasked)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, diffImage); err != nil {
		return DiffResult{}, fmt.Errorf("browser: encode diff png: %w", err)
	}
	result.DiffPNG = buf.Bytes()
	return result, nil
}

func maskedAt(rects []image.Rectangle, x, y int) bool {
	point := image.Pt(x, y)
	for _, rect := range rects {
		if point.In(rect) {
			return true
		}
	}
	return false
}

// LayoutChange 是元素布局变化。
type LayoutChange struct {
	Selector string `json:"selector"`
	Field    string `json:"field"`
	Before   int    `json:"before"`
	After    int    `json:"after"`
}

// CompareLayout 对比两份布局快照；Tolerance 内的位移不算变化。
func CompareLayout(baseline, candidate []LayoutBox, tolerance int) []LayoutChange {
	if tolerance < 0 {
		tolerance = 0
	}
	baseMap := indexLayout(baseline)
	candMap := indexLayout(candidate)
	keys := make([]string, 0, len(baseMap)+len(candMap))
	seen := map[string]bool{}
	for key := range baseMap {
		keys = append(keys, key)
		seen[key] = true
	}
	for key := range candMap {
		if !seen[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var changes []LayoutChange
	for _, key := range keys {
		before, hasBase := baseMap[key]
		after, hasCand := candMap[key]
		switch {
		case hasBase && !hasCand:
			changes = append(changes, LayoutChange{Selector: before.Selector, Field: "missing"})
		case !hasBase && hasCand:
			changes = append(changes, LayoutChange{Selector: after.Selector, Field: "added"})
		default:
			if absInt(before.X-after.X) > tolerance {
				changes = append(changes, LayoutChange{Selector: before.Selector, Field: "x", Before: before.X, After: after.X})
			}
			if absInt(before.Y-after.Y) > tolerance {
				changes = append(changes, LayoutChange{Selector: before.Selector, Field: "y", Before: before.Y, After: after.Y})
			}
			if absInt(before.Width-after.Width) > tolerance {
				changes = append(changes, LayoutChange{Selector: before.Selector, Field: "width", Before: before.Width, After: after.Width})
			}
			if absInt(before.Height-after.Height) > tolerance {
				changes = append(changes, LayoutChange{Selector: before.Selector, Field: "height", Before: before.Height, After: after.Height})
			}
		}
	}
	return changes
}

func indexLayout(boxes []LayoutBox) map[string]LayoutBox {
	counts := map[string]int{}
	out := make(map[string]LayoutBox, len(boxes))
	for _, box := range boxes {
		key := box.Selector
		if n := counts[key]; n > 0 {
			key = fmt.Sprintf("%s#%d", key, n)
		}
		counts[box.Selector]++
		out[key] = box
	}
	return out
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
