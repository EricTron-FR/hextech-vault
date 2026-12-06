package api

import (
	"net/http"

	"riftbound/internal/ledger"
	"riftbound/internal/push"
)

// ---- notifications on the phone (Web Push)

type pushInfoJSON struct {
	Key     string `json:"key"`     // what a browser needs to subscribe
	Devices int    `json:"devices"` // how many are subscribed
}

func (s *Server) pushInfo(w http.ResponseWriter, r *http.Request) (any, error) {
	key, err := push.PublicKey(r.Context(), s.DB)
	if err != nil {
		return nil, err
	}
	n, err := push.Count(r.Context(), s.DB)
	return pushInfoJSON{Key: key, Devices: n}, err
}

func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) (any, error) {
	var in push.Subscription
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := push.Subscribe(r.Context(), s.DB, in, s.day()); err != nil {
		return nil, &ledger.InputError{Msg: err.Error()}
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) (any, error) {
	var in push.Subscription
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, push.Unsubscribe(r.Context(), s.DB, in.Endpoint)
}

// pushTest sends a notification to every subscribed device, to check the whole path.
func (s *Server) pushTest(w http.ResponseWriter, r *http.Request) (any, error) {
	n, err := s.Push.Send(r.Context(), s.DB, push.Notice{Title: "Hextech Vault", Body: "Les notifications fonctionnent sur cet appareil.", URL: "/wishlist"})
	if err != nil {
		return nil, &ledger.InputError{Msg: "notification non partie : " + err.Error()}
	}
	if n == 0 {
		return nil, &ledger.InputError{Msg: "aucun appareil abonné"}
	}
	return map[string]int{"sent": n}, nil
}
