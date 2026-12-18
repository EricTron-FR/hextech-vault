// Package syncer runs the daily collection: catalogue, prices, backup, metrics.
package syncer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"riftbound/internal/advice"
	"strings"
	"time"
	_ "time/tzdata" // the day of a reading is a Paris date, even on a host without zoneinfo

	"riftbound/internal/alerts"
	"riftbound/internal/backup"
	"riftbound/internal/cardmarket"
	"riftbound/internal/catalogue"
	"riftbound/internal/images"
	"riftbound/internal/openrift"
	"riftbound/internal/products"
	"riftbound/internal/push"
	"riftbound/internal/rifthunt"
	"riftbound/internal/valuation"
)

type Config struct {
	DataDir    string
	MirrorDir  string           // second backup location, optional
	OpenRift   *openrift.Client // catalogue and Cardmarket product of each printing
	RiftHunt   *rifthunt.Client // second opinion on those products, image addresses
	Cardmarket *cardmarket.Client
	Images     *images.Downloader
	Now        func() time.Time
	SkipImages bool
	Mailer     alerts.Mailer // optional: price alerts are also sent by e-mail
	AppURL     string        // address of the web app, for the links in the alerts
	Push       push.Sender   // notifications on the subscribed phones
}

type StepResult struct {
	Name    string
	Err     error
	Skipped bool
	Detail  string
}

type Report struct {
	Day      string
	Steps    []StepResult
	Duration time.Duration
}

// Failed reports whether any step ended in error.
func (r Report) Failed() bool {
	for _, s := range r.Steps {
		if s.Err != nil {
			return true
		}
	}
	return false
}

const metricsFile = "metrics.prom"

var paris = mustLoad("Europe/Paris")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// Run performs every step. A failing step does not stop the following ones,
// except where one needs the other's result. The backup always runs, and the
// images come last: nothing that matters waits on a few thousand downloads.
func Run(ctx context.Context, db *sql.DB, cfg Config) Report {
	now := time.Now
	if cfg.Now != nil {
		now = cfg.Now
	}
	start := now()
	day := start.In(paris).Format("2006-01-02")
	r := Report{Day: day}
	valueFrom := day // first day whose value the reading changes
	var prices cardmarket.PriceStats
	var match cardmarket.MatchStats
	var merge rifthunt.MergeStats

	add := func(name string, detail string, err error) {
		r.Steps = append(r.Steps, StepResult{Name: name, Err: err, Detail: detail})
	}
	skip := func(name, why string) {
		r.Steps = append(r.Steps, StepResult{Name: name, Skipped: true, Detail: why})
	}

	// 1 to 3. Catalogue: the main source, completed and cross-checked by the second one.
	imageURLs := map[string]string{}
	func() {
		cards, sets, extras, err := cfg.OpenRift.Catalogue(ctx)
		if err != nil {
			add("openrift", "", err)
			skip("rifthunt", "catalogue principal indisponible")
			skip("catalogue", "catalogue principal indisponible")
			return
		}
		add("openrift", fmt.Sprintf("%d cartes, %d sets", len(cards), len(sets)), nil)

		extra, err := cfg.RiftHunt.Cards(ctx)
		if err != nil {
			add("rifthunt", "", err)
		} else {
			cards, merge = rifthunt.Merge(cards, extra)
			detail := fmt.Sprintf("%d numéros Cardmarket confirmés, %d complétés, %d divergents, %d cartes ajoutées",
				merge.Agree, merge.Filled, merge.Diverged, merge.Added)
			if merge.Diverged > 0 {
				detail += " (" + strings.Join(merge.DivergedKeys, ", ") + ")"
			}
			add("rifthunt", detail, nil)
		}

		st, err := catalogue.Import(ctx, db, sets, cards, day)
		if err == nil {
			for _, c := range cards {
				if c.ImageURL != "" {
					imageURLs[c.Key] = c.ImageURL
				} else if c.SpareImageURL != "" {
					imageURLs[c.Key] = c.SpareImageURL
				}
			}
		}
		if err == nil {
			err = catalogue.ImportTexts(ctx, db, extras.Texts)
		}
		if err == nil {
			err = catalogue.ImportBans(ctx, db, extras.Bans, extras.BansKnown)
		}
		if err == nil {
			err = advice.DefaultRotations(ctx, db)
		}
		add("catalogue", fmt.Sprintf("%d cartes, %d nouvelles, %d textes, %d bannies", st.Cards, st.NewCards, len(extras.Texts), len(extras.Bans)), err)
	}()

	// 4 and 5. Cardmarket files, mapping, then the day's prices.
	func() {
		snap, err := cfg.Cardmarket.Fetch(ctx)
		if err != nil {
			add("cardmarket", "", err)
			skip("prices", "fichiers Cardmarket indisponibles")
			return
		}
		match, err = cardmarket.Match(ctx, db, snap, day)
		if err != nil {
			add("cardmarket", "", err)
			skip("prices", "rattachement en erreur")
			return
		}
		add("cardmarket", fmt.Sprintf("%d produits de cartes, %d rattachés, %d non rattachés, %d conflits",
			match.Products, match.Matched, match.Unmatched, match.Conflicts), nil)
		// Each file is a reading of its own, under the minute it was published: a new file adds
		// a reading, the same file read again changes nothing.
		key := snap.Key(day)
		prices, err = cardmarket.RecordPrices(ctx, db, snap, key)
		add("prices", fmt.Sprintf("fichier du %s : %d relevés, %d reportés, %d suspects, %d sans cote",
			strings.Replace(key, "T", " ", 1), prices.Fresh, prices.Carried, prices.Suspect, prices.Unpriced), err)
		if err == nil {
			valueFrom = key[:10]
		}
	}()

	// Cards of the sealed products whose contents are fixed: read once per product, never over
	// what was entered by hand.
	func() {
		filled, err := products.FillRaritySets(ctx, db)
		if err != nil {
			add("contents", "", err)
			return
		}
		boxes, err := cfg.OpenRift.Boxes(ctx, func(name string) bool { return products.Wanting(ctx, db, name) })
		errs := []error{err}
		for _, b := range boxes {
			lines := make([]products.ContentInput, len(b.Lines))
			for i, l := range b.Lines {
				lines[i] = products.ContentInput{Key: l.Key, Finish: l.Finish, Qty: l.Qty}
			}
			n, err := products.Fill(ctx, db, b.Name, lines)
			filled += n
			errs = append(errs, err)
		}
		add("contents", fmt.Sprintf("%d coffrets remplis", filled), errors.Join(errs...))
	}()

	// Value of the collection (market and flow effects, set indexes). A file published on an
	// earlier day changes the value of that day too: every day since is told again.
	add("valuation", "", Revalue(ctx, db, valueFrom, day))

	// Wished cards that fell to the price asked: a notice in the app, a notification on the
	// subscribed phones, and an e-mail if one is set up. The notice in the app never depends on the other two.
	func() {
		due, err := alerts.Raise(ctx, db, day)
		if err != nil {
			add("alerts", "", err)
			return
		}
		if len(due) == 0 {
			add("alerts", "aucune carte voulue sous son seuil", nil)
			return
		}
		told := []string{"dans l'application"}
		var errs []error
		title, body := alerts.Summary(due)
		if n, err := cfg.Push.Send(ctx, db, push.Notice{Title: title, Body: body, URL: "/wishlist"}); err != nil {
			errs = append(errs, fmt.Errorf("notification non partie : %w", err))
		} else if n > 0 {
			told = append(told, fmt.Sprintf("sur %d appareils", n))
		}
		if cfg.Mailer.Configured() {
			subject, text := alerts.Message(due, cfg.AppURL)
			if err := cfg.Mailer.Send(subject, text); err != nil {
				errs = append(errs, fmt.Errorf("courriel non parti : %w", err))
			} else {
				told = append(told, "par courriel")
			}
		}
		add("alerts", fmt.Sprintf("%d cartes signalées %s", len(due), strings.Join(told, ", ")), errors.Join(errs...))
	}()

	// Owned cards that rose to the price asked: a notice in the app and a notification, no e-mail.
	func() {
		due, err := alerts.RaiseHigh(ctx, db, day)
		if err != nil {
			add("highs", "", err)
			return
		}
		if len(due) == 0 {
			add("highs", "aucune carte possédée au-dessus de son seuil", nil)
			return
		}
		detail := fmt.Sprintf("%d cartes signalées dans l'application", len(due))
		title, body := alerts.SummaryHigh(due)
		n, err := cfg.Push.Send(ctx, db, push.Notice{Title: title, Body: body, URL: "/"})
		if err != nil {
			err = fmt.Errorf("notification non partie : %w", err)
		} else if n > 0 {
			detail += fmt.Sprintf(", sur %d appareils", n)
		}
		add("highs", detail, err)
	}()

	// Advice to buy and to sell: opened, kept up to date and closed; a notification for each card
	// newly to sell, never twice for the same advice.
	func() {
		news, err := advice.Run(ctx, db, day)
		if err != nil {
			add("advice", "", err)
			return
		}
		buy, sell, err := advice.Open(ctx, db, day)
		if err != nil {
			add("advice", "", err)
			return
		}
		detail := fmt.Sprintf("%d conseils d'achat, %d à vendre dont %d nouveau", len(buy), len(sell), len(news))
		if len(news) > 0 {
			n, err := cfg.Push.Send(ctx, db, push.Notice{Title: "À vendre", Body: sellBody(news), URL: "/conseils?onglet=vendre"})
			if err != nil {
				err = fmt.Errorf("notification non partie : %w", err)
			} else if n > 0 {
				detail += fmt.Sprintf(", sur %d appareils", n)
			}
			add("advice", detail, err)
			return
		}
		add("advice", detail, nil)
	}()

	// 6. Backup, whatever happened above.
	detail, err := Backup(ctx, db, cfg, start)
	add("backup", detail, err)

	// 7. Images.
	if cfg.SkipImages {
		skip("images", "désactivées")
	} else {
		dl := cfg.Images
		if dl == nil {
			dl = images.New()
		}
		ok, failed, err := dl.Download(ctx, db, cfg.DataDir, imageURLs)
		add("images", fmt.Sprintf("%d téléchargées, %d en échec", ok, failed), err)
	}

	// 8. Metrics.
	r.Duration = now().Sub(start)
	err = writeMetrics(ctx, db, cfg.DataDir, r, start, merge, match, prices)
	add("metrics", "", err)
	return r
}

// Backup copies the database, prunes old copies and mirrors the new one.
func Backup(ctx context.Context, db *sql.DB, cfg Config, at time.Time) (string, error) {
	local := at.In(paris)
	dir := filepath.Join(cfg.DataDir, "backups")
	path, err := backup.Run(ctx, db, dir, local.Format("2006-01-02"))
	if err != nil {
		return "", err
	}
	removed, err := backup.Prune(dir, local)
	if err != nil {
		return path, err
	}
	detail := fmt.Sprintf("%s, %d anciennes supprimées", filepath.Base(path), len(removed))
	if cfg.MirrorDir != "" {
		if err := backup.Mirror(path, cfg.MirrorDir, local); err != nil {
			return detail, fmt.Errorf("copie vers %s: %w", cfg.MirrorDir, err)
		}
		detail += ", copiée vers " + cfg.MirrorDir
	}
	return detail, nil
}

var lastSuccessLine = regexp.MustCompile(`(?m)^riftbound_sync_last_success_timestamp_seconds (\d+)$`)

func writeMetrics(ctx context.Context, db *sql.DB, dataDir string, r Report, start time.Time,
	merge rifthunt.MergeStats, match cardmarket.MatchStats, prices cardmarket.PriceStats) error {
	path := filepath.Join(dataDir, metricsFile)
	lastSuccess := "0"
	if old, err := os.ReadFile(path); err == nil {
		if m := lastSuccessLine.FindSubmatch(old); m != nil {
			lastSuccess = string(m[1])
		}
	}
	if !r.Failed() {
		lastSuccess = fmt.Sprint(start.Unix())
	}
	var cards int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM card`).Scan(&cards); err != nil {
		return err
	}

	var b strings.Builder
	gauge := func(name, help string, value any) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n%s %v\n", name, help, name, name, value)
	}
	gauge("riftbound_sync_last_run_timestamp_seconds", "Début du dernier relevé.", start.Unix())
	gauge("riftbound_sync_last_success_timestamp_seconds", "Début du dernier relevé sans aucune étape en erreur.", lastSuccess)
	gauge("riftbound_sync_duration_seconds", "Durée du dernier relevé.", fmt.Sprintf("%.3f", r.Duration.Seconds()))
	fmt.Fprint(&b, "# HELP riftbound_sync_step_failed 1 si l'étape a échoué au dernier relevé.\n# TYPE riftbound_sync_step_failed gauge\n")
	for _, s := range r.Steps {
		failed := 0
		if s.Err != nil {
			failed = 1
		}
		fmt.Fprintf(&b, "riftbound_sync_step_failed{step=%q} %d\n", s.Name, failed)
	}
	gauge("riftbound_catalogue_cards", "Cartes au catalogue.", cards)
	gauge("riftbound_catalogue_sources_diverged", "Cartes dont les deux sources donnent un produit Cardmarket différent.", merge.Diverged)
	gauge("riftbound_cardmarket_products_unmatched", "Produits Cardmarket (cartes) rattachés à aucune carte.", match.Unmatched)
	gauge("riftbound_cardmarket_match_conflicts", "Produits Cardmarket revendiqués par plusieurs cartes.", match.Conflicts)
	gauge("riftbound_prices_fresh", "Prix relevés au dernier relevé.", prices.Fresh)
	gauge("riftbound_prices_carried", "Prix reportés faute de cote du jour.", prices.Carried)
	gauge("riftbound_prices_suspect", "Prix marqués suspects au dernier relevé.", prices.Suspect)
	gauge("riftbound_card_finishes_unpriced", "Finitions et produits sans aucune cote.", prices.Unpriced)

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Revalue computes the value of the collection for each day from one to another, both included.
// It goes back ten days at most: an older file is history, not a correction.
func Revalue(ctx context.Context, db *sql.DB, from, to string) error {
	end, err := time.Parse("2006-01-02", to)
	if err != nil {
		return err
	}
	start, err := time.Parse("2006-01-02", from)
	if err != nil || start.After(end) {
		start = end
	}
	if limit := end.AddDate(0, 0, -10); start.Before(limit) {
		start = limit
	}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if err := valuation.Snapshot(ctx, db, d.Format("2006-01-02")); err != nil {
			return err
		}
	}
	return nil
}

// sellBody names the cards newly to sell: three at most, then how many more.
func sellBody(list []advice.Advice) string {
	names := []string{}
	for i, a := range list {
		if i == 3 {
			names = append(names, fmt.Sprintf("et %d autres", len(list)-3))
			break
		}
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}
