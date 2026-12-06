// Package cardmarket reads Cardmarket's public daily price files, keeps the
// product-to-card mapping and records the daily prices.
package cardmarket

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata" // readings are told in Paris time, even on a host without zoneinfo
)

const (
	DefaultBaseURL = "https://downloads.s3.cardmarket.com/productCatalog"
	RiftboundGame  = 22
	userAgent      = "riftbound-collection (usage privé)"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
	Game    int
}

func New() *Client {
	return &Client{BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 60 * time.Second}, Game: RiftboundGame}
}

// Product is one line of a Cardmarket product list.
type Product struct {
	ID        int    `json:"idProduct"`
	Name      string `json:"name"`
	Category  int    `json:"idCategory"`
	Expansion int    `json:"idExpansion"`
	DateAdded string `json:"dateAdded"`
}

// Quote is one line of the price guide, in euros. A nil or zero value means no quote.
// Avg is the average sale price, the quote the collection is valued at.
type Quote struct {
	ID        int      `json:"idProduct"`
	Avg       *float64 `json:"avg"`
	AvgFoil   *float64 `json:"avg-foil"`
	Trend     *float64 `json:"trend"`
	Low       *float64 `json:"low"`
	TrendFoil *float64 `json:"trend-foil"`
	LowFoil   *float64 `json:"low-foil"`
}

// Snapshot is the three files of one day.
type Snapshot struct {
	CreatedAt           string
	Singles, NonSingles []Product
	Quotes              map[int]Quote
}

// Fetch downloads the price guide and both product lists. Any file that is
// missing, empty or of another shape is an error: nothing is returned partially.
func (c *Client) Fetch(ctx context.Context) (*Snapshot, error) {
	game := c.Game
	if game == 0 {
		game = RiftboundGame
	}
	var guide priceGuide
	if err := c.get(ctx, fmt.Sprintf("/priceGuide/price_guide_%d.json", game), &guide); err != nil {
		return nil, err
	}
	snap, err := guide.snapshot()
	if err != nil {
		return nil, err
	}
	for _, list := range []struct {
		path string
		into *[]Product
	}{
		{fmt.Sprintf("/productList/products_singles_%d.json", game), &snap.Singles},
		{fmt.Sprintf("/productList/products_nonsingles_%d.json", game), &snap.NonSingles},
	} {
		var body struct {
			Products *[]Product `json:"products"`
		}
		if err := c.get(ctx, list.path, &body); err != nil {
			return nil, err
		}
		if body.Products == nil || len(*body.Products) == 0 {
			return nil, fmt.Errorf("cardmarket: %s sans clé products ou vide", list.path)
		}
		for _, p := range *body.Products {
			if p.ID == 0 || p.Name == "" {
				return nil, fmt.Errorf("cardmarket: %s contient un produit sans idProduct ou sans nom", list.path)
			}
		}
		*list.into = *body.Products
	}
	return snap, nil
}

// minPricedShare is the lowest share of products carrying a trend for the guide
// to be trusted (about 85 % on 2026-12-05). Below it the price fields were most
// likely renamed; recording it would carry every price forward and report success.
const minPricedShare = 0.25

func positive(v *float64) bool { return v != nil && *v > 0 }

func (c *Client) get(ctx context.Context, path string, into any) error {
	httpc := c.HTTP
	if httpc == nil {
		httpc = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpc.Do(req)
	if err != nil {
		return fmt.Errorf("cardmarket: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cardmarket: %s: HTTP %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("cardmarket: %s: %w", path, err)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("cardmarket: %s: %w", path, err)
	}
	return nil
}

type priceGuide struct {
	CreatedAt   string   `json:"createdAt"`
	PriceGuides *[]Quote `json:"priceGuides"`
}

// snapshot checks a price guide and indexes its quotes. Missing, empty or mostly without prices
// is an error.
func (guide priceGuide) snapshot() (*Snapshot, error) {
	if guide.PriceGuides == nil || len(*guide.PriceGuides) == 0 {
		return nil, fmt.Errorf("cardmarket: guide des prix sans clé priceGuides ou vide")
	}
	snap := &Snapshot{CreatedAt: guide.CreatedAt, Quotes: make(map[int]Quote, len(*guide.PriceGuides))}
	for _, q := range *guide.PriceGuides {
		if q.ID == 0 {
			return nil, fmt.Errorf("cardmarket: ligne du guide des prix sans idProduct")
		}
		snap.Quotes[q.ID] = q
	}
	priced := 0
	for _, q := range snap.Quotes {
		if positive(q.Avg) || positive(q.AvgFoil) || positive(q.Trend) || positive(q.TrendFoil) {
			priced++
		}
	}
	if float64(priced) < minPricedShare*float64(len(snap.Quotes)) {
		return nil, fmt.Errorf("cardmarket: %d produits sur %d seulement ont un prix (format du guide modifié ?)", priced, len(snap.Quotes))
	}
	return snap, nil
}

// ReadGuide reads a price guide kept aside (a file downloaded by hand): its quotes, without the
// lists of products.
func ReadGuide(r io.Reader) (*Snapshot, error) {
	body, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return nil, err
	}
	var guide priceGuide
	if err := json.Unmarshal(body, &guide); err != nil {
		return nil, fmt.Errorf("cardmarket: guide des prix illisible : %w", err)
	}
	return guide.snapshot()
}

var paris = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		panic(err)
	}
	return loc
}()

// Key is what the prices of the file are recorded under: the minute it was published, in Paris
// time ("2026-12-05T21:14"). Cardmarket publishes at no fixed hour and sometimes twice a day:
// each file so gets its own reading, and the same file read again changes nothing. A file
// without a readable date, or dated after the day of the reading, is recorded under that day.
func (s *Snapshot) Key(reading string) string {
	at, err := time.Parse("2006-01-02T15:04:05-0700", s.CreatedAt)
	if err != nil {
		return reading
	}
	key := at.In(paris).Format("2006-01-02T15:04")
	if key[:10] > reading {
		return reading
	}
	return key
}
