// Package api serves the collection over HTTP: a JSON API under /api, the
// card images under /images, and the web app for every other path.
package api

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"riftbound/internal/ledger"
	"riftbound/internal/products"
	"riftbound/internal/push"
	"riftbound/internal/scan"
	"riftbound/internal/valuation"
)

var paris = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		panic(err)
	}
	return loc
}()

type Server struct {
	DB      *sql.DB
	DataDir string
	Static  fs.FS            // the built web app; nil serves the API only
	Now     func() time.Time // nil = time.Now
	Scan    *scan.Index      // nil = no card scanner
	Push    push.Sender      // notifications on the subscribed phones
}

// time_ is the clock of the server, the test's when it has one.
func time_(s *Server) time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func parseDay(day string) (time.Time, error) { return time.Parse("2006-01-02", day) }

func (s *Server) day() string {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	return now().In(paris).Format("2006-01-02")
}

type handler func(w http.ResponseWriter, r *http.Request) (any, error)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	api := func(pattern string, h handler) {
		mux.Handle(pattern, gzipped(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			out, err := h(w, r)
			if err != nil {
				writeError(w, err)
				return
			}
			if r.Method != http.MethodGet && r.URL.Path != "/api/scan" && !strings.HasPrefix(r.URL.Path, "/api/drafts/") {
				// The day's value follows every write, whatever screen is open. A failure here
				// does not undo the write: the next reading recomputes it.
				if err := valuation.Snapshot(r.Context(), s.DB, s.day()); err != nil {
					log.Printf("valeur du jour : %v", err)
				}
			}
			if out == nil {
				return // the handler wrote the response itself
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(out)
		})))
	}
	api("GET /api/catalog", s.catalog)
	api("GET /api/sets", s.sets)
	api("GET /api/texts", s.texts)
	api("PATCH /api/sets/{code}", s.patchSet)
	api("POST /api/sets/{code}/fill", s.fillSet)
	api("POST /api/movements", s.addMovement)
	api("POST /api/quick", s.quick)
	api("POST /api/scan", s.scan)
	api("GET /api/movements", s.movements)
	api("POST /api/movements/{id}/undo", s.undo)
	api("GET /api/cards/{key}", s.card)
	api("POST /api/cards", s.createCard)
	api("PUT /api/cards/{key}/image", s.cardImage)
	api("PUT /api/finishes/{id}/manual", s.manualPrice)
	api("GET /api/products", s.products)
	api("PUT /api/products/{id}", s.saveProduct)
	api("POST /api/products/{id}/holdings", s.acquire)
	api("POST /api/product-holdings/{id}/open", s.open)
	api("DELETE /api/product-holdings/{id}", s.removeHolding)
	api("GET /api/market/summary", s.summary)
	api("GET /api/market/history", s.history)
	api("GET /api/market/rises", s.rises)
	api("GET /api/wishes", s.wishes)
	api("PUT /api/wishes/{key}", s.putWish)
	api("POST /api/wishes/seen", s.wishesSeen)
	api("DELETE /api/wishes/{key}", s.deleteWish)
	api("GET /api/watches", s.watches)
	api("PUT /api/watches/{key}", s.putWatch)
	api("POST /api/watches/seen", s.watchesSeen)
	api("GET /api/backup", s.backup)
	api("PUT /api/purchases/{kind}/{id}", s.putPaid)
	api("PUT /api/sales/{id}", s.putSold)
	api("GET /api/profit", s.profit)
	api("GET /api/advice", s.advice)
	api("PUT /api/advice/fees", s.putFees)
	api("GET /api/meta-flags", s.metaFlags)
	api("PUT /api/meta-flags/{key}", s.putMetaFlag)
	api("DELETE /api/meta-flags/{key}", s.deleteMetaFlag)
	api("PUT /api/sets/{code}/rotation", s.putRotation)
	api("PUT /api/purchases/movement/{id}/resale", s.putResale)
	api("GET /api/drafts/{name}", s.draft)
	api("PUT /api/drafts/{name}", s.putDraft)
	api("GET /api/decks", s.decks)
	api("POST /api/decks", s.createDeck)
	api("PUT /api/decks/{id}", s.saveDeck)
	api("DELETE /api/decks/{id}", s.deleteDeck)
	api("GET /api/deck-versions", s.deckVersions)
	api("POST /api/decks/{id}/versions", s.keepVersion)
	api("DELETE /api/deck-versions/{id}", s.dropVersion)
	api("GET /api/deck-plans", s.deckPlans)
	api("PUT /api/decks/{id}/plans", s.putPlan)
	api("DELETE /api/decks/{id}/plans", s.dropPlan)
	api("GET /api/games", s.games)
	api("POST /api/games", s.addGame)
	api("PUT /api/games/{id}", s.saveGame)
	api("DELETE /api/games/{id}", s.dropGame)
	api("GET /api/bans", s.bans)
	api("GET /api/push", s.pushInfo)
	api("POST /api/push/subscribe", s.pushSubscribe)
	api("POST /api/push/unsubscribe", s.pushUnsubscribe)
	api("POST /api/push/test", s.pushTest)
	api("GET /api/binders", s.binders)
	api("POST /api/binders", s.createBinder)
	api("PUT /api/binders/{id}", s.saveBinder)
	api("DELETE /api/binders/{id}", s.deleteBinder)
	api("GET /api/export/collection.csv", s.exportCollection)
	api("GET /api/export/journal.csv", s.exportJournal)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, ledger.ErrNotFound)
	})

	images := http.StripPrefix("/images/", http.FileServer(http.Dir(filepath.Join(s.DataDir, "images"))))
	mux.HandleFunc("GET /images/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r) // no directory listings
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=604800")
		images.ServeHTTP(w, r)
	})
	if s.Static != nil {
		mux.Handle("/", s.app())
	}
	return mux
}

// app serves the built files and, for any other path, index.html: the routes live in the browser.
func (s *Server) app() http.Handler {
	files := http.FileServerFS(s.Static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if f, err := s.Static.Open(name); err == nil {
				f.Close()
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(s.Static, "index.html")
		if err != nil {
			http.Error(w, "application web non construite (npm run build dans web/)", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	var input *ledger.InputError
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &input), errors.As(err, &syntax), errors.As(err, &typ), errors.Is(err, errBadRequest):
		status = http.StatusBadRequest
	case errors.Is(err, ledger.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		status = http.StatusNotFound
	case errors.Is(err, ledger.ErrInsufficient), errors.Is(err, ledger.ErrAlreadyUndone), errors.Is(err, products.ErrOpened):
		status = http.StatusConflict
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		log.Printf("api: %v", err)
		msg = "erreur interne"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

var errBadRequest = errors.New("requête invalide")

func decode(r *http.Request, into any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		var syntax *json.SyntaxError
		var typ *json.UnmarshalTypeError
		if errors.As(err, &syntax) || errors.As(err, &typ) {
			return err
		}
		return errBadRequest
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, ledger.ErrNotFound
	}
	return id, nil
}

type gzipWriter struct {
	http.ResponseWriter
	gz *gzip.Writer
}

func (g gzipWriter) Write(b []byte) (int, error) { return g.gz.Write(b) }

func gzipped(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		next.ServeHTTP(gzipWriter{w, gz}, r)
	})
}

// ---- journal

func (s *Server) addMovement(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Key, Finish, Lang, Origin, Note string
		Qty                             int
		PaidCents                       *int // for the whole line; optional
		ReceivedCents                   *int // a removal sold, for the whole line; optional
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	m, err := ledger.Add(r.Context(), s.DB, ledger.Input{Key: in.Key, Finish: in.Finish, Lang: in.Lang, Qty: in.Qty,
		Origin: in.Origin, Note: in.Note}, s.day())
	if err == nil && in.PaidCents != nil && *in.PaidCents > 0 && in.Qty > 0 {
		if err = setPaid(r.Context(), s.DB, "movement", m.ID, in.PaidCents); err == nil {
			m.PaidCents = in.PaidCents
		}
	}
	if err == nil && in.ReceivedCents != nil && *in.ReceivedCents > 0 && in.Qty < 0 {
		if err = setSold(r.Context(), s.DB, m.ID, in.ReceivedCents); err == nil {
			m.Received, m.Origin = in.ReceivedCents, "vente"
		}
	}
	return m, err
}

func (s *Server) quick(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ Text, Lang, Origin string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return ledger.QuickAdd(r.Context(), s.DB, in.Text, in.Lang, in.Origin, s.day())
}

func (s *Server) movements(w http.ResponseWriter, r *http.Request) (any, error) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return ledger.List(r.Context(), s.DB, limit, r.URL.Query().Get("card"))
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return ledger.Undo(r.Context(), s.DB, id, s.day())
}

func (s *Server) fillSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ Lang string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	added, batch, err := ledger.FillSet(r.Context(), s.DB, r.PathValue("code"), in.Lang, s.day())
	if err != nil {
		return nil, err
	}
	return map[string]any{"added": added, "batch": batch}, nil
}

// ---- products

func (s *Server) products(w http.ResponseWriter, r *http.Request) (any, error) {
	return products.List(r.Context(), s.DB)
}

func (s *Server) saveProduct(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var u products.Update
	if err := decode(r, &u); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, products.Save(r.Context(), s.DB, id, u)
}

func (s *Server) acquire(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct{ Opened, Cards bool }
	decode(r, &in) // the body is optional
	holding, err := products.Acquire(r.Context(), s.DB, id, s.day())
	if err != nil {
		return nil, err
	}
	added := 0
	if in.Opened { // the box is already open: its cards come in if asked, otherwise they are in the collection already
		if in.Cards {
			added, err = products.Open(r.Context(), s.DB, holding, s.day())
		} else {
			err = products.MarkOpened(r.Context(), s.DB, holding, s.day())
		}
		if err != nil {
			products.Remove(r.Context(), s.DB, holding, s.day()) // do not leave a sealed copy behind a refused request
			return nil, err
		}
	}
	return map[string]any{"id": holding, "added": added}, nil
}

func (s *Server) open(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	in := struct{ Cards bool }{Cards: true}
	decode(r, &in) // the body is optional
	if !in.Cards {
		return map[string]int{"added": 0}, products.MarkOpened(r.Context(), s.DB, id, s.day())
	}
	added, err := products.Open(r.Context(), s.DB, id, s.day())
	return map[string]int{"added": added}, err
}

func (s *Server) removeHolding(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	removed, err := products.Remove(r.Context(), s.DB, id, s.day())
	if err != nil {
		return nil, err
	}
	// Its price goes with it: a later copy must not inherit it.
	_, err = s.DB.ExecContext(r.Context(), `DELETE FROM purchase WHERE kind = 'holding' AND ref_id = ?`, id)
	return map[string]int{"removed": removed}, err
}

// ---- market

func (s *Server) summary(w http.ResponseWriter, r *http.Request) (any, error) {
	return valuation.Summarize(r.Context(), s.DB, s.day())
}

// rises: ?days=7|30|0 (0: since the first reading), &mine=1 for the cards owned only.
func (s *Server) rises(w http.ResponseWriter, r *http.Request) (any, error) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	return valuation.RisesOver(r.Context(), s.DB, s.day(), days, r.URL.Query().Get("mine") == "1")
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) (any, error) {
	scope := r.URL.Query().Get("scope")
	if scope == "" {
		scope = "all"
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if err := valuation.Snapshot(r.Context(), s.DB, s.day()); err != nil {
		return nil, err
	}
	return valuation.History(r.Context(), s.DB, scope, days)
}
