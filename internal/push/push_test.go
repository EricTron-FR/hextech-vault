package push

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"riftbound/internal/testdb"
)

var ctx = context.Background()

// device makes the keys a browser would hand over with its subscription.
func device(t *testing.T, endpoint string) Subscription {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	s := Subscription{Endpoint: endpoint}
	s.Keys.P256dh = base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	s.Keys.Auth = base64.RawURLEncoding.EncodeToString(auth)
	return s
}

func TestKeysAreMadeOnceAndKept(t *testing.T) {
	db := testdb.Open(t)
	pub, err := PublicKey(ctx, db)
	if err != nil || len(pub) < 80 {
		t.Fatalf("public key %q, %v", pub, err)
	}
	again, _ := PublicKey(ctx, db)
	if again != pub {
		t.Error("the key changed between two calls: every device would have to subscribe again")
	}
}

func TestSendReachesEveryDeviceAndForgetsTheGoneOnes(t *testing.T) {
	db := testdb.Open(t)
	var got []*http.Request
	alive := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r)
		w.WriteHeader(http.StatusCreated)
	}))
	defer alive.Close()
	gone := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusGone) }))
	defer gone.Close()

	if err := Subscribe(ctx, db, device(t, alive.URL+"/a"), "2026-12-05"); err != nil {
		t.Fatal(err)
	}
	if err := Subscribe(ctx, db, device(t, alive.URL+"/a"), "2026-12-06"); err != nil {
		t.Fatalf("subscribing twice from one device: %v", err)
	}
	Subscribe(ctx, db, device(t, gone.URL+"/b"), "2026-12-05")
	if err := Subscribe(ctx, db, Subscription{Endpoint: "http://plain.example/x"}, "2026-12-05"); err == nil {
		t.Error("a subscription without keys or over plain http must be refused")
	}
	if n, _ := Count(ctx, db); n != 2 {
		t.Fatalf("devices = %d, want 2", n)
	}

	s := Sender{Client: alive.Client()} // both test servers share the test certificate authority
	sent, err := s.Send(ctx, db, Notice{Title: "2 cartes sous ton prix", Body: "Seal of Rage 19,01 €", URL: "/wishlist"})
	if err != nil || sent != 1 {
		t.Fatalf("sent = %d, %v", sent, err)
	}
	if len(got) != 1 || got[0].Method != "POST" || got[0].Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(got[0].Header.Get("Authorization"), "vapid ") || got[0].Header.Get("TTL") == "" {
		t.Fatalf("push request: %+v", got)
	}
	if n, _ := Count(ctx, db); n != 1 {
		t.Errorf("the device that is gone should be forgotten: %d left", n)
	}
	if err := Unsubscribe(ctx, db, alive.URL+"/a"); err != nil {
		t.Fatal(err)
	}
	if n, _ := Count(ctx, db); n != 0 {
		t.Errorf("unsubscribed device still there: %d", n)
	}
	if sent, err := s.Send(ctx, db, Notice{Title: "x"}); sent != 0 || err != nil {
		t.Errorf("no device: %d, %v", sent, err)
	}
}
