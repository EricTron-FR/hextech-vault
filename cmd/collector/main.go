// Command collector feeds the Riftbound collection database: catalogue, daily prices, backups.
package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"database/sql"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"riftbound/internal/alerts"
	"riftbound/internal/api"
	"riftbound/internal/cardmarket"
	"riftbound/internal/openrift"
	"riftbound/internal/push"
	"riftbound/internal/rifthunt"
	"riftbound/internal/scan"
	"riftbound/internal/syncer"
	"riftbound/web"

	"riftbound/internal/store"
)

var errUsage = errors.New("usage")

const usage = `usage: collector <commande>

  serve                                sert l'application web et son API (ADDR, défaut :4002)
  sync [--skip-images]                 relevé complet : catalogue, prix du jour, sauvegarde
  backup                               sauvegarde seule
  mail-test                            envoie un courriel d'essai avec les réglages SMTP_* et ALERT_TO
  migrate                              crée ou met à jour la base
  prices list                          lectures de prix gardées (une par fichier Cardmarket)
  prices add <price_guide.json>        ajoute un fichier de prix gardé à part, à son heure de publication
  prices forget <clé>                  retire une lecture, ex. 2026-12-05 ou 2026-12-05T21:14
  match list                           produits Cardmarket (cartes) rattachés à rien
  match set <idProduct> <clé carte>    rattache un produit à une carte, ex. 907588 ogn-255
  match ignore <idProduct>             écarte un produit de la liste
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "migrate":
		err = cmdMigrate()
	case "sync":
		err = cmdSync(os.Args[2:])
	case "backup":
		err = cmdBackup()
	case "match":
		err = cmdMatch(os.Args[2:])
	case "prices":
		err = cmdPrices(os.Args[2:])
	case "serve":
		err = cmdServe()
	case "mail-test":
		err = cmdMailTest()
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if errors.Is(err, errUsage) {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur:", err)
		os.Exit(1)
	}
}

func dataDir() string {
	if d := os.Getenv("DATA_DIR"); d != "" {
		return d
	}
	return "data"
}

func openDB() (*sql.DB, error) {
	return store.Open(filepath.Join(dataDir(), "riftbound.db"))
}

func cmdMigrate() error {
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	v, err := store.Version(db)
	if err != nil {
		return err
	}
	fmt.Printf("schema version %d\n", v)
	return nil
}

func cmdMatch(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	switch {
	case args[0] == "list" && len(args) == 1:
		list, err := cardmarket.ListUnmatched(ctx, db)
		if err != nil {
			return err
		}
		for _, u := range list {
			fmt.Printf("%d\t%d\t%s\n", u.ID, u.Expansion, u.Name)
		}
		fmt.Fprintf(os.Stderr, "%d produits non rattachés (idProduct, extension, nom)\n", len(list))
		return nil
	case args[0] == "set" && len(args) == 3:
		id, err := strconv.Atoi(args[1])
		if err != nil {
			return errUsage
		}
		if err := cardmarket.SetManual(ctx, db, id, args[2]); err != nil {
			return err
		}
		fmt.Printf("produit %d rattaché à %s\n", id, args[2])
		return nil
	case args[0] == "ignore" && len(args) == 2:
		id, err := strconv.Atoi(args[1])
		if err != nil {
			return errUsage
		}
		if err := cardmarket.Ignore(ctx, db, id); err != nil {
			return err
		}
		fmt.Printf("produit %d ignoré\n", id)
		return nil
	}
	return errUsage
}

func config() syncer.Config {
	cfg := syncer.Config{
		DataDir:    dataDir(),
		MirrorDir:  os.Getenv("BACKUP_MIRROR_DIR"),
		OpenRift:   openrift.New(),
		RiftHunt:   rifthunt.New(),
		Cardmarket: cardmarket.New(),
		Now:        time.Now,
		Mailer: alerts.Mailer{Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"), User: os.Getenv("SMTP_USER"),
			Pass: os.Getenv("SMTP_PASS"), From: os.Getenv("ALERT_FROM"), To: os.Getenv("ALERT_TO")},
		AppURL: os.Getenv("APP_URL"),
		Push:   pusher(),
	}
	if u := os.Getenv("OPENRIFT_URL"); u != "" {
		cfg.OpenRift.BaseURL = u
	}
	if u := os.Getenv("RIFTHUNT_URL"); u != "" {
		cfg.RiftHunt.BaseURL = u
	}
	if u := os.Getenv("CARDMARKET_URL"); u != "" {
		cfg.Cardmarket.BaseURL = u
	}
	return cfg
}

// pusher identifies this server to the push services by the address of the app when it has a
// public-looking one, and by nothing personal otherwise.
func pusher() push.Sender {
	if u := os.Getenv("APP_URL"); strings.HasPrefix(u, "https://") {
		return push.Sender{Contact: u}
	}
	return push.Sender{}
}

var errSyncFailed = errors.New("au moins une étape a échoué")

func cmdSync(args []string) error {
	cfg := config()
	for _, a := range args {
		if a != "--skip-images" {
			return errUsage
		}
		cfg.SkipImages = true
	}
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	r := syncer.Run(context.Background(), db, cfg)
	fmt.Printf("relevé du %s (%s)\n", r.Day, r.Duration.Round(time.Millisecond))
	for _, s := range r.Steps {
		switch {
		case s.Err != nil:
			fmt.Printf("  %-10s ERREUR  %v\n", s.Name, s.Err)
		case s.Skipped:
			fmt.Printf("  %-10s sautée  %s\n", s.Name, s.Detail)
		default:
			fmt.Printf("  %-10s ok      %s\n", s.Name, s.Detail)
		}
	}
	if r.Failed() {
		return errSyncFailed
	}
	return nil
}

func cmdBackup() error {
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	detail, err := syncer.Backup(context.Background(), db, config(), time.Now())
	if err != nil {
		return err
	}
	fmt.Println("sauvegarde:", detail)
	return nil
}

// cmdServe runs the web app until it is told to stop.
func cmdServe() error {
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":4002"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The scanner's index is built aside, then again every six hours: the daily reading brings new pictures.
	index := &scan.Index{}
	go func() {
		for {
			if n, err := index.Build(ctx, db, dataDir()); err != nil {
				fmt.Fprintln(os.Stderr, "scanner :", err)
			} else {
				fmt.Println("scanner :", n, "images prêtes")
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(6 * time.Hour):
			}
		}
	}()
	srv := &http.Server{
		Addr:              addr,
		Handler:           visits((&api.Server{DB: db, DataDir: dataDir(), Static: web.Dist(), Scan: index, Push: pusher()}).Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	fmt.Println("riftbound : en écoute sur", addr)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

// visits logs the pages asked for and who asked, so that "it does not load on my phone" can be
// told apart from "the phone never reached the Raspberry". Pictures and scripts are left out.
func visits(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/images/") && !strings.HasPrefix(r.URL.Path, "/assets/") && !strings.HasPrefix(r.URL.Path, "/api/") {
			from := r.RemoteAddr
			if f := r.Header.Get("X-Forwarded-For"); f != "" {
				from = f + " (https)"
			}
			fmt.Println("visite :", from, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}

// cmdMailTest checks the mail settings without waiting for a price to fall.
func cmdMailTest() error {
	m := config().Mailer
	if !m.Configured() {
		return errors.New("courriel non configuré : il faut SMTP_HOST, SMTP_USER, SMTP_PASS et ALERT_TO")
	}
	subject, body := alerts.Message([]alerts.Alert{{Key: "ogn-001", Set: "OGN", Number: "001", Name: "Carte d'essai", Finish: "normal", PriceCents: 123, MaxCents: 150}}, os.Getenv("APP_URL"))
	if err := m.Send("[essai] "+subject, "Ceci est un essai des alertes de prix.\n\n"+body); err != nil {
		return err
	}
	fmt.Println("courriel d'essai envoyé à", m.To)
	return nil
}

// cmdPrices looks after the readings of prices by hand: a file kept aside is added under the
// minute it was published, a reading entered under a wrong key is taken out.
func cmdPrices(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	today := time.Now().In(paris).Format("2006-01-02")
	switch {
	case args[0] == "list" && len(args) == 1:
		list, err := cardmarket.Readings(ctx, db)
		if err != nil {
			return err
		}
		for _, r := range list {
			fmt.Printf("%s\t%d cotes\n", r.Key, r.Points)
		}
		return nil
	case args[0] == "add" && len(args) == 2:
		f, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		snap, err := cardmarket.ReadGuide(f)
		if err != nil {
			return err
		}
		key := snap.Key(today)
		st, err := cardmarket.RecordPrices(ctx, db, snap, key)
		if err != nil {
			return err
		}
		fmt.Printf("lecture %s : %d relevés, %d reportés, %d suspects, %d sans cote\n", key, st.Fresh, st.Carried, st.Suspect, st.Unpriced)
		return syncer.Revalue(ctx, db, key[:10], today)
	case args[0] == "forget" && len(args) == 2:
		n, err := cardmarket.Forget(ctx, db, args[1])
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("aucune lecture sous la clé %s (voir : collector prices list)", args[1])
		}
		fmt.Printf("lecture %s retirée : %d cotes\n", args[1], n)
		return syncer.Revalue(ctx, db, args[1][:min(10, len(args[1]))], today)
	}
	return errUsage
}

var paris = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		panic(err)
	}
	return loc
}()
