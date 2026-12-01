package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

const cafeSub = "geo:52.44154,13.59291?q=Caf%C3%A9%20Wolf&u=50"

// signed: a review as the library of Mangrove signs it (header with kid PEM on one line)
func signed(t *testing.T, key *ecdsa.PrivateKey, payload any) string {
	t.Helper()
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	head, _ := json.Marshal(map[string]string{"alg": "ES256", "typ": "JWT", "kid": "-----BEGIN PUBLIC KEY-----" + base64.StdEncoding.EncodeToString(der) + "-----END PUBLIC KEY-----"})
	body, _ := json.Marshal(payload)
	data := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	sum := sha256.Sum256([]byte(data))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	n := (key.Curve.Params().BitSize + 7) / 8
	sig := make([]byte, 2*n)
	r.FillBytes(sig[:n])
	s.FillBytes(sig[n:])
	return data + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestReview(t *testing.T) {
	f := newFakeAbout(t)
	s := aboutServer(t, f)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	now := time.Now().Unix()
	good := map[string]any{"sub": cafeSub, "iat": now, "rating": 75, "opinion": "Gut und günstig.", "metadata": map[string]any{"client_id": "https://hippomaps.ch", "nickname": "Ana", "language": "de"}}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for a, b := range good {
			m[a] = b
		}
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	send := func(osm, jwt string) (int, string) {
		w := postJSON(s, "/labs/maps/api/review", map[string]string{"osm": osm, "jwt": jwt})
		var e struct{ Error string }
		json.Unmarshal(w.Body.Bytes(), &e)
		return w.Code, e.Error
	}

	// the page learns the subject of a place that takes reviews, none for a town
	if a := aboutGet(t, s, "osm=node/1&lang=de"); a.Sub != cafeSub {
		t.Errorf("subject of the café: %q", a.Sub)
	}
	if a := aboutGet(t, s, "osm=relation/1682248&lang=de"); a.Sub != "" {
		t.Errorf("subject of a town: %q", a.Sub)
	}
	calls := f.mgCalls.Load()

	// a good review goes to Mangrove as it is, and the reviews of the place are asked again
	jwt := signed(t, key, good)
	if code, e := send("node/1", jwt); code != 204 {
		t.Fatalf("good review: %d %s", code, e)
	}
	if got, _ := f.submitted.Load().(string); got != jwt {
		t.Errorf("sent to Mangrove: %q", got)
	}
	aboutGet(t, s, "osm=node/1&lang=de")
	if f.mgCalls.Load() != calls+1 {
		t.Errorf("reviews not asked again after a review")
	}
	// stars alone, words alone
	if code, e := send("node/1", signed(t, key, with("opinion", nil))); code != 204 {
		t.Errorf("rating alone: %d %s", code, e)
	}
	if code, e := send("node/1", signed(t, key, with("rating", nil))); code != 204 {
		t.Errorf("opinion alone: %d %s", code, e)
	}

	// refused before Mangrove
	tampered := strings.Split(jwt, ".")
	b, _ := json.Marshal(with("rating", 100))
	tampered[1] = base64.RawURLEncoding.EncodeToString(b)
	other := with("sub", "geo:47.37000,8.54000?q=Br%C3%BCcke&u=50")
	for _, c := range []struct {
		osm, jwt, want string
	}{
		{"node/1", strings.Join(tampered, "."), "signature"},
		{"node/1", "a.b", "jwt"},
		{"node/2", jwt, "sub"},                   // another place
		{"node/1", signed(t, key, other), "sub"}, // a subject the page did not give
		{"relation/1682248", jwt, "sub"},         // a town
		{"node/1", signed(t, key, with("rating", 101)), "rating"},
		{"node/1", signed(t, key, with("rating", 12.5)), "rating"},
		{"node/1", signed(t, key, with("opinion", strings.Repeat("ä", opinionMax+1))), "opinion"},
		{"node/1", signed(t, key, with("iat", now-7200)), "iat"},
		{"node/1", signed(t, key, map[string]any{"sub": cafeSub, "iat": now}), "empty"},
		{"node/1", signed(t, key, with("action", "delete")), "action"},
		{"node/1", signed(t, key, with("images", []any{map[string]string{"src": "https://example.invalid/a.jpg"}})), "images"},
		{"node/1", signed(t, key, with("metadata", map[string]any{"is_generated": true})), "metadata"},
		{"node/1", signed(t, key, with("metadata", map[string]any{"nickname": strings.Repeat("n", nicknameMax+1)})), "metadata"},
		{"node/1", signed(t, key, with("metadata", map[string]any{"client_id": "http://hippomaps.ch"})), "metadata"},
		{"foo/1", jwt, "osm"},
	} {
		f.submitted.Store("")
		if code, e := send(c.osm, c.jwt); code != 400 || e != c.want {
			t.Errorf("%s %s: %d %q, want 400 %q", c.osm, c.want, code, e, c.want)
		}
		if got, _ := f.submitted.Load().(string); got != "" {
			t.Errorf("%s: sent to Mangrove", c.want)
		}
	}
	// a key of another curve
	k384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if code, e := send("node/1", signed(t, k384, good)); code != 400 || e != "key" {
		t.Errorf("P-384 key: %d %q", code, e)
	}

	// Mangrove refuses: 502
	f.submitRefused.Store(true)
	if code, e := send("node/1", signed(t, key, good)); code != 502 || e != "mangrove" {
		t.Errorf("refused: %d %q", code, e)
	}
	f.submitRefused.Store(false)

	// ten reviews an hour from one address
	s2 := aboutServer(t, f)
	n := 0
	for i := 0; i < reviewsPerHour+2; i++ {
		if w := postJSON(s2, "/labs/maps/api/review", map[string]string{"osm": "node/1", "jwt": jwt}); w.Code == 204 {
			n++
		} else if w.Code != 429 {
			t.Fatalf("review %d: %d", i, w.Code)
		}
	}
	if n != reviewsPerHour {
		t.Errorf("%d reviews taken in an hour", n)
	}
}

// Reviews signed by web/mangrove.js and by MapComplete (taken from the API of Mangrove) pass the checks at their date
func TestReviewSigners(t *testing.T) {
	for _, c := range []struct{ file, sub string }{
		{"testdata/review-hippomaps.jwt", cafeSub},
		{"testdata/review-mapcomplete.jwt", "geo:49.4679592,11.0006856?u=30&q=ABF-Apotheke"},
	} {
		b, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		jwt := strings.TrimSpace(string(b))
		parts := strings.Split(jwt, ".")
		body, _ := base64.RawURLEncoding.DecodeString(parts[1])
		var p struct{ Iat int64 }
		json.Unmarshal(body, &p)
		got, bad := checkReview(jwt, time.Unix(p.Iat, 0))
		if bad != "" || got.Sub != c.sub {
			t.Errorf("%s: %q %q", c.file, bad, got.Sub)
		}
		if _, bad := checkReview(jwt, time.Unix(p.Iat, 0).Add(2*time.Hour)); bad != "iat" {
			t.Errorf("%s two hours later: %q", c.file, bad)
		}
	}
}

func TestEscapeComponent(t *testing.T) {
	// as encodeURIComponent of JavaScript
	for in, want := range map[string]string{
		"Café Wolf":             "Caf%C3%A9%20Wolf",
		"Bar & Grill (Zürich)!": "Bar%20%26%20Grill%20(Z%C3%BCrich)!",
		"a/b?c=d#e+f,g;h:i@j$":  "a%2Fb%3Fc%3Dd%23e%2Bf%2Cg%3Bh%3Ai%40j%24",
		"it's ~*_-.":            "it's%20~*_-.",
	} {
		if got := escapeComponent(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := reviewSubject(" Bar & Grill ", 47.123456, 8.5); got != "geo:47.12346,8.50000?q=Bar%20%26%20Grill&u=50" {
		t.Errorf("subject: %q", got)
	}
}
