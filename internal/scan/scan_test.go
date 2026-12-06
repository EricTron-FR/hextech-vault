package scan

import (
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"riftbound/internal/testdb"
)

// picture draws a card-shaped image of coloured blocks, different for each seed.
func picture(seed int64) *image.RGBA {
	r := rand.New(rand.NewSource(seed))
	img := image.NewRGBA(image.Rect(0, 0, 252, 352))
	for by := 0; by < 8; by++ {
		for bx := 0; bx < 6; bx++ {
			c := color.RGBA{uint8(r.Intn(256)), uint8(r.Intn(256)), uint8(r.Intn(256)), 255}
			for y := by * 44; y < (by+1)*44; y++ {
				for x := bx * 42; x < (bx+1)*42; x++ {
					img.SetRGBA(x, y, c)
				}
			}
		}
	}
	return img
}

// photo imitates a phone picture: the card darker, smaller than the frame and off centre, on a table.
func photo(card *image.RGBA) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, 300, 420))
	for i := range out.Pix {
		out.Pix[i] = 90
	}
	b := card.Bounds()
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := card.RGBAAt(x, y)
			out.SetRGBA(x+30, y+28, color.RGBA{uint8(float64(c.R)*0.7 + 20), uint8(float64(c.G)*0.7 + 20), uint8(float64(c.B)*0.7 + 20), 255})
		}
	}
	return out
}

func TestMatchFindsThePhotographedCard(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "images", "thumb"), 0o755)
	rows, _ := db.Query(`SELECT riftbound_id FROM card ORDER BY id`)
	var keys []string
	for rows.Next() {
		var k string
		rows.Scan(&k)
		keys = append(keys, k)
	}
	rows.Close()
	for i, k := range keys {
		f, _ := os.Create(filepath.Join(dir, "images", "thumb", k+".jpg"))
		jpeg.Encode(f, picture(int64(i)), nil)
		f.Close()
		db.Exec(`UPDATE card SET image_path = ? WHERE riftbound_id = ?`, "images/"+k+".jpg", k)
	}
	// One card has no picture on disk: it is skipped, not fatal.
	db.Exec(`UPDATE card SET image_path = 'images/gone.jpg' WHERE riftbound_id = ?`, keys[0])

	ix := &Index{}
	if ix.Ready() {
		t.Fatal("ready before being built")
	}
	n, err := ix.Build(context.Background(), db, dir)
	if err != nil || n != len(keys)-1 || !ix.Ready() {
		t.Fatalf("built %d of %d, %v", n, len(keys)-1, err)
	}
	for _, i := range []int{3, 9, 14} {
		got := ix.Match(photo(picture(int64(i))), 3)
		if len(got) != 3 || got[0].Key != keys[i] {
			t.Errorf("card %s: got %+v", keys[i], got)
		}
		if got[0].Score <= got[1].Score {
			t.Errorf("the right card should stand out: %+v", got)
		}
	}
}
