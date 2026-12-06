package cardmarket

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestFetchDecodes(t *testing.T) {
	snap := snapshot(t)
	if len(snap.Singles) != 6 || len(snap.NonSingles) != 2 || len(snap.Quotes) != 8 {
		t.Fatalf("singles=%d nonsingles=%d quotes=%d, want 6 2 8", len(snap.Singles), len(snap.NonSingles), len(snap.Quotes))
	}
	q := snap.Quotes[845712]
	if q.Avg == nil || *q.Avg != 0.07 || q.AvgFoil == nil || *q.AvgFoil != 0.25 || q.Trend == nil || *q.Trend != 0.07 || q.Low == nil || *q.Low != 0.02 || q.TrendFoil == nil || *q.TrendFoil != 0.24 {
		t.Errorf("quote 845712 = %+v", q)
	}
	if f := snap.Quotes[847508].TrendFoil; f == nil || *f != 2572.24 {
		t.Errorf("quote 847508 foil = %v", f)
	}
	if q := snap.Quotes[845721]; q.Trend == nil || *q.Trend != 151.97 {
		t.Errorf("sealed quote = %+v", q)
	}
	p := snap.Singles[0]
	if p.ID != 845712 || p.Name != "Blazing Scorcher" || p.Category != 1655 || p.Expansion != 6286 || p.DateAdded != "2025-08-28 14:10:58" {
		t.Errorf("first single = %+v", p)
	}
	if snap.CreatedAt == "" {
		t.Error("CreatedAt is empty")
	}
}

func TestFetchRejectsUnexpectedShape(t *testing.T) {
	for path, body := range map[string]string{
		"/priceGuide/price_guide_22.json":       `{"foo":[]}`,
		"/productList/products_singles_22.json": `{"version":1,"products":[]}`,
	} {
		_, err := fixtures(t, map[string]string{path: body}, 0).Fetch(context.Background())
		if err == nil {
			t.Errorf("%s = %s: want an error", path, body)
		}
	}
}

func TestFetchHTTPError(t *testing.T) {
	_, err := fixtures(t, nil, 403).Fetch(context.Background())
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v, want one naming 403", err)
	}
}

func TestFetchRejectsGuideWithoutAnyPrice(t *testing.T) {
	// The envelope is right but the price fields were renamed: every quote decodes to nil.
	body := `{"version":1,"createdAt":"x","priceGuides":[{"idProduct":845712,"price":0.07},{"idProduct":847455,"price":0.7}]}`
	_, err := fixtures(t, map[string]string{"/priceGuide/price_guide_22.json": body}, 0).Fetch(context.Background())
	if err == nil {
		t.Fatal("want an error when no product carries a price: recording it would carry every price forward and report success")
	}
}

func TestAFileIsRecordedUnderTheMinuteItWasPublished(t *testing.T) {
	for at, want := range map[string]string{
		"2026-12-05T00:53:25+0100": "2026-12-05T00:53",
		"2026-12-05T21:14:50+0100": "2026-12-05T21:14",
		"2026-07-01T22:30:00+0000": "2026-07-02T00:30", // Paris time, whatever the file's offset
		"not a date":               "2026-12-09",
		"":                         "2026-12-09",
		"2026-12-20T12:00:00+0100": "2026-12-09", // dated after the reading: a clock gone wrong
	} {
		if got := (&Snapshot{CreatedAt: at}).Key("2026-12-09"); got != want {
			t.Errorf("file of %q recorded under %s, want %s", at, got, want)
		}
	}
}

func TestReadGuideTakesAFileKeptAside(t *testing.T) {
	f, err := os.Open("testdata/price_guide.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	snap, err := ReadGuide(f)
	if err != nil || snap.CreatedAt != "2026-12-05T00:53:25+0100" || len(snap.Quotes) == 0 {
		t.Fatalf("snap = %+v, %v", snap, err)
	}
	if _, err := ReadGuide(strings.NewReader(`{"products":[]}`)); err == nil {
		t.Error("a file that is not a price guide must be refused")
	}
}
