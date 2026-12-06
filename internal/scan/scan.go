// Package scan recognises a card from a photo by comparing it with the catalogue's pictures.
//
// Each picture is reduced to a small colour grid, centred and scaled so that lighting weighs little.
// The photo is reduced the same way, at several framings, and the nearest pictures win.
// Printings that share their art (a promo and its plain card) cannot be told apart: the caller
// shows several candidates and the person picks.
package scan

import (
	"context"
	"database/sql"
	"image"
	_ "image/jpeg" // photos of off-catalogue cards
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	prepW, prepH = 84, 116 // the photo, shrunk once
	gridW, gridH = 21, 29  // the grid compared, close to a card's 63:88
	toneWeight   = 0.25    // share of the colours in the comparison, the rest going to the edges
)

type entry struct {
	key string
	vec []float32
}

// Index holds the catalogue's pictures in comparable form. The zero value is empty and usable.
type Index struct {
	mu      sync.RWMutex
	entries []entry
}

// Candidate is a card the photo may show; Score runs from -1 to 1, higher is closer.
type Candidate struct {
	Key   string  `json:"key"`
	Score float64 `json:"score"`
}

func (ix *Index) Ready() bool {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return len(ix.entries) > 0
}

// Build reads every card picture under dataDir and replaces the index. Cards whose picture is
// missing or unreadable are left out. It returns the number of cards indexed.
func (ix *Index) Build(ctx context.Context, db *sql.DB, dataDir string) (int, error) {
	rows, err := db.QueryContext(ctx, `SELECT riftbound_id, image_path FROM card WHERE image_path IS NOT NULL AND image_path <> ''`)
	if err != nil {
		return 0, err
	}
	type job struct{ key, file string }
	var jobs []job
	for rows.Next() {
		var key, img string
		if err := rows.Scan(&key, &img); err != nil {
			rows.Close()
			return 0, err
		}
		base := path.Base(img)
		thumb := strings.TrimSuffix(base, path.Ext(base)) + ".webp"
		if path.Ext(base) == ".jpg" {
			thumb = base
		}
		jobs = append(jobs, job{key, filepath.Join(dataDir, "images", "thumb", thumb)})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	out := make([]entry, len(jobs))
	var wg sync.WaitGroup
	next := make(chan int)
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				img, err := load(jobs[i].file)
				if err != nil {
					continue
				}
				out[i] = entry{jobs[i].key, describe(prepare(img), 0, 0, 1)}
			}
		}()
	}
feed:
	for i := range jobs {
		select {
		case next <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	kept := out[:0]
	for _, e := range out {
		if e.vec != nil {
			kept = append(kept, e)
		}
	}
	ix.mu.Lock()
	ix.entries = kept
	ix.mu.Unlock()
	return len(kept), nil
}

func load(file string) (image.Image, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if strings.HasSuffix(file, ".webp") {
		return webp.Decode(f)
	}
	img, _, err := image.Decode(f)
	return img, err
}

// prepare shrinks any picture to a fixed small size.
func prepare(img image.Image) *image.RGBA {
	small := image.NewRGBA(image.Rect(0, 0, prepW, prepH))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
	return small
}

// describe reduces the part of img of the given size (1 = all of it), shifted by dx, dy (fractions
// of the picture), to a grid of colours with the mean removed and unit length.
func describe(img *image.RGBA, dx, dy, size float64) []float32 {
	w, h := float64(prepW)*size, float64(prepH)*size
	x0 := (float64(prepW)-w)/2 + dx*float64(prepW)
	y0 := (float64(prepH)-h)/2 + dy*float64(prepH)
	vec := make([]float32, gridW*gridH*3)
	var mean [3]float64
	for gy := 0; gy < gridH; gy++ {
		for gx := 0; gx < gridW; gx++ {
			ax, bx := clamp(x0+w*float64(gx)/gridW, prepW), clamp(x0+w*float64(gx+1)/gridW, prepW)
			ay, by := clamp(y0+h*float64(gy)/gridH, prepH), clamp(y0+h*float64(gy+1)/gridH, prepH)
			if bx <= ax {
				bx = ax + 1
			}
			if by <= ay {
				by = ay + 1
			}
			var sum [3]float64
			n := 0.0
			for y := ay; y < by && y < prepH; y++ {
				for x := ax; x < bx && x < prepW; x++ {
					p := img.Pix[y*img.Stride+x*4:]
					sum[0] += float64(p[0])
					sum[1] += float64(p[1])
					sum[2] += float64(p[2])
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			for c := 0; c < 3; c++ {
				v := sum[c] / n
				vec[(gy*gridW+gx)*3+c] = float32(v)
				mean[c] += v
			}
		}
	}
	// Two views of the same grid, each of unit length: the colours with their mean removed, which
	// carries the overall look, and the differences between neighbouring cells, which a glare or a
	// shadow spread over the card barely moves.
	cells := float64(gridW * gridH)
	tone := make([]float32, len(vec))
	for i := range vec {
		tone[i] = vec[i] - float32(mean[i%3]/cells)
	}
	edges := make([]float32, 0, 2*len(vec))
	for gy := 0; gy < gridH; gy++ {
		for gx := 0; gx < gridW; gx++ {
			for c := 0; c < 3; c++ {
				i := (gy*gridW+gx)*3 + c
				var right, down float32
				if gx+1 < gridW {
					right = vec[i+3] - vec[i]
				}
				if gy+1 < gridH {
					down = vec[i+gridW*3] - vec[i]
				}
				edges = append(edges, right, down)
			}
		}
	}
	vec = append(unit(tone, toneWeight), unit(edges, 1-toneWeight)...)
	return vec
}

// unit scales v so that its squared length is weight.
func unit(v []float32, weight float64) []float32 {
	norm := 0.0
	for _, x := range v {
		norm += float64(x) * float64(x)
	}
	if norm == 0 {
		return v
	}
	k := float32(math.Sqrt(weight / norm))
	for i := range v {
		v[i] *= k
	}
	return v
}

func clamp(v float64, max int) int {
	i := int(v)
	if i < 0 {
		return 0
	}
	if i > max-1 {
		return max - 1
	}
	return i
}

// Match returns the n cards closest to the photo, best first. The photo is expected to show the
// card upright and somewhere near the middle of the frame; framings down to 60 % of it, and off centre, are tried.
func (ix *Index) Match(photo image.Image, n int) []Candidate {
	small := prepare(photo)
	var views [][]float32
	for _, size := range []float64{1, 0.92, 0.84, 0.76, 0.68, 0.6} {
		for _, dy := range []float64{-0.04, 0, 0.04} {
			for _, dx := range []float64{-0.04, 0, 0.04} {
				views = append(views, describe(small, dx, dy, size))
			}
		}
	}
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	out := make([]Candidate, len(ix.entries))
	var wg sync.WaitGroup
	workers := runtime.NumCPU()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := w; i < len(ix.entries); i += workers {
				e := ix.entries[i]
				best := float32(-1)
				for _, v := range views {
					var dot float32
					for k := range v {
						dot += v[k] * e.vec[k]
					}
					if dot > best {
						best = dot
					}
				}
				out[i] = Candidate{e.key, float64(best)}
			}
		}(w)
	}
	wg.Wait()
	sort.Slice(out, func(a, b int) bool { return out[a].Score > out[b].Score })
	if len(out) > n {
		out = out[:n]
	}
	return out
}
