package main

import (
	"log/slog"
	"math"
	"sync"
)

const bailout = 1 << 16 * 1 << 16
const smooth_exp = 0.75

type MandelbrotService struct {
	logger *slog.Logger
}

type CoordinateSystem struct {
	XMin float64 `json:"xMin"`
	XMax float64 `json:"xMax"`
	YMin float64 `json:"yMin"`
	YMax float64 `json:"yMax"`
}

type renderer struct {
	width    int
	height   int
	maxIter  int
	cs       CoordinateSystem
	palette  []uint32
	img      []uint8
	smooth   []float64 // NaN = not yet computed
	regionID []int     // integer bucket of smooth value; -2 = not computed, -1 = interior
	filled   []bool
}

type point struct {
	x, y int
}

var mooreDir = [8][2]int{
	{1, 0}, {1, 1}, {0, 1}, {-1, 1},
	{-1, 0}, {-1, -1}, {0, -1}, {1, -1},
}

func (ms *MandelbrotService) Render(width, height, maxIter int, cs CoordinateSystem, palette []uint32, traceBorders bool) []uint8 {
	img := make([]uint8, width*height*4)

	r := newRenderer(width, height, maxIter, cs, palette, img)

	if traceBorders {
		ms.borderTracingSingle(r, width, height)
	} else {
		// ms.escapeTimeSingle(r)
		escapeTimeMulti(r, 100)
	}

	return img
}

func (ms *MandelbrotService) borderTracingSingle(r *renderer, width, height int) {
	worklist := []point{}

	// ── Step 1: compute all four canvas edges ─────────────────────────────
	for x := range width {
		r.computePixel(x, 0)
		worklist = append(worklist, point{x, 0})
		if height > 1 {
			r.computePixel(x, height-1)
			worklist = append(worklist, point{x, height - 1})
		}
	}
	for y := 1; y < height-1; y++ {
		r.computePixel(0, y)
		worklist = append(worklist, point{0, y})
		if width > 1 {
			r.computePixel(width-1, y)
			worklist = append(worklist, point{width - 1, y})
		}
	}

	// ── Step 2: trace each untraced region found on the edges ─────────────
	// As we trace we discover neighbouring regions and add them too.
	for len(worklist) > 0 {
		p := worklist[len(worklist)-1]
		worklist = worklist[:len(worklist)-1]

		i := r.idx(p.x, p.y)
		if r.filled[i] {
			continue
		}

		bkt := r.regionID[i]

		// Interior pixels (-1) are colored black; no fill needed.
		if bkt == -1 {
			r.filled[i] = true
			continue
		}

		border := r.traceBorder(p.x, p.y)

		// Flood-fill the interior with a representative smooth value.
		fillVal := borderSmoothValue(border, r.smooth, width)
		if seed, ok := r.interiorSeed(border); ok {
			r.floodFill(seed.x, seed.y, bkt, fillVal)
		}

		// Discover neighbouring regions: check every border pixel's
		// neighbours for a different bucket that hasn't been traced yet.
		for _, bp := range border {
			for _, d := range mooreDir {
				nx, ny := bp.x+d[0], bp.y+d[1]
				if !r.inBounds(nx, ny) {
					continue
				}
				r.computePixel(nx, ny)
				ni := r.idx(nx, ny)
				if !r.filled[ni] && r.regionID[ni] != bkt {
					worklist = append(worklist, point{nx, ny})
				}
			}
		}
	}

	// ── Step 3: compute any pixels missed by tracing ──────────────────────
	// This handles thin filaments and isolated pixels near the set boundary.
	for y := range height {
		for x := range width {
			i := r.idx(x, y)
			if !r.filled[i] {
				r.computePixel(x, y)
				r.filled[i] = true
			}
		}
	}

	// ── Step 4: write all pixels to the image buffer ──────────────────────
	for y := range height {
		for x := range width {
			r.colorPixel(x, y, r.smooth[r.idx(x, y)])
		}
	}
}

func (ms *MandelbrotService) escapeTimeSingle(r *renderer) {
	dx := (r.cs.XMax - r.cs.XMin) / float64(r.width)
	dy := (r.cs.YMax - r.cs.YMin) / float64(r.height)

	y0 := r.cs.YMin
	for j := range r.height {
		x0 := r.cs.XMin
		for i := range r.width {
			s := r.escape(x0, y0)
			r.colorPixel(i, j, s)
			x0 += dx
		}
		y0 += dy
	}
}

func escapeTimeMulti(r *renderer, n int) {
	blockHeight := r.height / n
	rem := r.height % n

	dx := (r.cs.XMax - r.cs.XMin) / float64(r.width)
	dy := (r.cs.YMax - r.cs.YMin) / float64(r.height)

	var wg sync.WaitGroup

	for k := range n {
		wg.Add(1)
		go func(k int) {
			defer wg.Done()

			y0 := r.cs.YMin + float64(k*blockHeight)*dy
			for j := k * blockHeight; j < (k+1)*blockHeight; j++ {
				x0 := r.cs.XMin
				for i := range r.width {
					s := r.escape(x0, y0)
					r.colorPixel(i, j, s)
					x0 += dx
				}
				y0 += dy
			}
		}(k)
	}

	wg.Go(func() {
		y0 := r.cs.YMin + float64((n-1)*blockHeight)*dy
		for j := (n - 1) * blockHeight; j < (n-1)*blockHeight+rem; j++ {
			x0 := r.cs.XMin
			for i := range r.width {
				s := r.escape(x0, y0)
				r.colorPixel(i, j, s)
				x0 += dx
			}
			y0 += dy
		}
	})

	wg.Wait()
}

func newRenderer(width, height, maxIter int, cs CoordinateSystem, palette []uint32, img []uint8) *renderer {
	n := width * height
	smooth := make([]float64, n)
	regionID := make([]int, n)
	filled := make([]bool, n)

	for i := range n {
		smooth[i] = math.NaN()
		regionID[i] = -2
	}

	return &renderer{
		width:    width,
		height:   height,
		maxIter:  maxIter,
		cs:       cs,
		palette:  palette,
		img:      img,
		smooth:   smooth,
		regionID: regionID,
		filled:   filled,
	}
}

// computePixel runs the escape calculation for one pixel and caches results.
func (r *renderer) computePixel(x, y int) {
	i := r.idx(x, y)
	if !math.IsNaN(r.smooth[i]) {
		return // already computed
	}
	cx := r.cs.XMin + float64(x)*(r.cs.XMax-r.cs.XMin)/float64(r.width)
	cy := r.cs.YMin + float64(y)*(r.cs.YMax-r.cs.YMin)/float64(r.height)
	s := r.escape(cx, cy)
	r.smooth[i] = s
	r.regionID[i] = bucket(s)
}

func (r *renderer) escape(x0, y0 float64) float64 {
	var x, y float64
	for i := range r.maxIter {
		x2, y2 := x*x, y*y
		if x2+y2 > bailout {
			log_zn := math.Log(x2+y2) / 2
			nu := math.Log(log_zn/math.Ln2) / math.Ln2
			return float64(i) + 1 - nu
		}
		y = (x+x)*y + y0
		x = x2 - y2 + x0
	}
	return -1
}

func (rdr *renderer) colorPixel(x, y int, s float64) {
	idx := y*rdr.width*4 + x*4

	if s < 0 {
		rdr.img[idx] = 0
		rdr.img[idx+1] = 0
		rdr.img[idx+2] = 0
		rdr.img[idx+3] = 255
		return
	}

	maxIterF := float64(rdr.maxIter)
	palLenF := float64(len(rdr.palette))
	v := math.Mod(math.Pow(math.Pow(s/maxIterF, smooth_exp)*palLenF, 1.5), palLenF)
	vFloor := math.Floor(v)
	vFloorI := int(vFloor)
	c1 := rdr.palette[vFloorI%len(rdr.palette)]
	c2 := rdr.palette[(vFloorI+1)%len(rdr.palette)]
	t := v - vFloor

	r := lerpUint8(red(c1), red(c2), t)
	g := lerpUint8(green(c1), green(c2), t)
	b := lerpUint8(blue(c1), blue(c2), t)

	rdr.img[idx] = r
	rdr.img[idx+1] = g
	rdr.img[idx+2] = b
	rdr.img[idx+3] = 255
}

func (r *renderer) inBounds(x, y int) bool {
	return x >= 0 && x < r.width && y >= 0 && y < r.height
}

func (r *renderer) idx(x, y int) int {
	return y*r.width + x
}

// traceBorder walks the boundary of the region containing (sx, sy) and
// returns the ordered set of border pixels. Jacob's stopping criterion is
// used so the walk always terminates.
func (r *renderer) traceBorder(sx, sy int) []point {
	bkt := r.regionID[r.idx(sx, sy)]
	border := []point{}
	visited := make(map[int]bool) // idx -> seen as start candidate

	x, y := sx, sy
	backtrack := 4 // start as if we came from the West

	for {
		i := r.idx(x, y)
		if visited[i] {
			break
		}
		visited[i] = true
		border = append(border, point{x, y})
		r.filled[i] = true

		moved := false
		for step := 1; step <= 8; step++ {
			dir := (backtrack + step) % 8
			nx, ny := x+mooreDir[dir][0], y+mooreDir[dir][1]
			if !r.inBounds(nx, ny) {
				continue
			}
			r.computePixel(nx, ny)
			if r.regionID[r.idx(nx, ny)] == bkt {
				backtrack = (dir + 4) % 8
				x, y = nx, ny
				moved = true
				break
			}
		}
		if !moved {
			break // isolated pixel or 1-px filament
		}
	}
	return border
}

// floodFill fills the interior of a traced region from seed pixel (sx, sy).
// It only fills pixels whose regionID matches bkt, so it cannot bleed into
// neighbouring regions.  Uses an explicit stack to avoid recursion depth
// issues (important for TinyGo / WASM).
func (r *renderer) floodFill(sx, sy, bkt int, fillSmooth float64) {
	stack := []point{{sx, sy}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if !r.inBounds(p.x, p.y) {
			continue
		}
		i := r.idx(p.x, p.y)
		if r.filled[i] {
			continue
		}

		r.computePixel(p.x, p.y)
		if r.regionID[i] != bkt {
			continue // different region — stop here
		}

		r.smooth[i] = fillSmooth
		r.filled[i] = true

		stack = append(stack, point{p.x + 1, p.y})
		stack = append(stack, point{p.x - 1, p.y})
		stack = append(stack, point{p.x, p.y + 1})
		stack = append(stack, point{p.x, p.y - 1})
	}
}

// interiorSeed steps from a border pixel toward the centroid of the border
// to find a pixel that is inside the region but not yet filled.
func (r *renderer) interiorSeed(border []point) (point, bool) {
	if len(border) == 0 {
		return point{}, false
	}
	cx, cy := 0, 0
	for _, p := range border {
		cx += p.x
		cy += p.y
	}
	cx /= len(border)
	cy /= len(border)

	// Walk from the first border point toward the centroid.
	p := border[0]
	for range 20 {
		p.x += sign(cx - p.x)
		p.y += sign(cy - p.y)
		if !r.inBounds(p.x, p.y) {
			break
		}
		if !r.filled[r.idx(p.x, p.y)] {
			return p, true
		}
	}
	return point{}, false
}

func sign(v int) int {
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}

// borderSmoothValue returns a representative smooth value for filling the
// interior of a region — the mean of the border pixels' smooth values.
func borderSmoothValue(border []point, smooth []float64, width int) float64 {
	sum := 0.0
	for _, p := range border {
		sum += smooth[p.y*width+p.x]
	}
	return sum / float64(len(border))
}

func red(argb uint32) uint8 {
	return uint8((argb >> 16) & 255)
}

func green(argb uint32) uint8 {
	return uint8((argb >> 8) & 255)
}

func blue(argb uint32) uint8 {
	return uint8(argb & 255)
}

func lerpUint8(a, b uint8, t float64) uint8 {
	return uint8(float64(a)*(1-t) + float64(b)*t)
}

// bucket converts a smooth value to an integer region identifier.
func bucket(s float64) int {
	if s < 0 {
		return -1 // interior
	}
	return int(s)
}
