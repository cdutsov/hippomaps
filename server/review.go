package server

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"math/big"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// A review of a place for Mangrove (POST {base}/api/review, {"osm":"node/123","jwt":"..."}): the page signs it with a key
// kept on the device (ECDSA P-256, as the library of Mangrove does), the server checks it and passes it on, so Mangrove
// does not learn the address of the visitor. Checked:
//
//	the signature, with the public key the review names (kid, PEM)
//	the subject: the place given, as /api/about names it (reviewSubject)
//	the fields: a rating 0 to 100 and/or an opinion of at most 1000 letters, the date within an hour of now,
//	metadata client_id (https), nickname (50 letters), language, osm_id; nothing else
//
// 204 when Mangrove took it; 400 {"error": field} for a review that fails a check; 502 {"error":"mangrove"} when
// Mangrove refused it or did not answer.

const (
	reviewsPerHour  = 10
	opinionMax      = 1000 // letters, the limit of Mangrove
	nicknameMax     = 50
	reviewBodyMax   = 16 << 10
	reviewIatWindow = time.Hour
)

var reviewMetadata = map[string]bool{"client_id": true, "nickname": true, "language": true, "osm_id": true}

type reviewPayload struct {
	Sub      string         `json:"sub"`
	Iat      int64          `json:"iat"`
	Rating   *float64       `json:"rating"`
	Opinion  string         `json:"opinion"`
	Metadata map[string]any `json:"metadata"`
}

func (s *Server) review(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, reviewBodyMax)
	var in struct {
		OSM string `json:"osm"`
		JWT string `json:"jwt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		reviewError(w, http.StatusBadRequest, "json")
		return
	}
	m := osmIDRe.FindStringSubmatch(in.OSM)
	if m == nil {
		reviewError(w, http.StatusBadRequest, "osm")
		return
	}
	now := time.Now()
	p, bad := checkReview(in.JWT, now)
	if bad != "" {
		reviewError(w, http.StatusBadRequest, bad)
		return
	}
	if !s.reviewsPerIP.allow(visitor(r), now) {
		http.Error(w, "too many reviews", http.StatusTooManyRequests)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	place, err := s.placeTags(ctx, m[0])
	if err != nil {
		s.log.Warn("review: place failed", "osm", m[0], "err", err)
		reviewError(w, http.StatusBadGateway, "upstream")
		return
	}
	if place == nil || !s.reviewable(place) || p.Sub != reviewSubject(place.Tags["name"], place.Lat, place.Lon) {
		reviewError(w, http.StatusBadRequest, "sub")
		return
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.cfg.MangroveAPI, "/")+"/submit", strings.NewReader(in.JWT))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("User-Agent", s.cfg.UserAgent)
	res, err := s.client.Do(req)
	if err != nil {
		s.log.Warn("review: mangrove failed", "osm", m[0], "err", err)
		reviewError(w, http.StatusBadGateway, "mangrove")
		return
	}
	why, _ := io.ReadAll(io.LimitReader(res.Body, 300))
	res.Body.Close()
	if res.StatusCode/100 != 2 {
		s.log.Warn("review: mangrove refused", "osm", m[0], "status", res.StatusCode, "why", string(why))
		reviewError(w, http.StatusBadGateway, "mangrove")
		return
	}
	s.abouts.reviews.drop(p.Sub) // the next page shows it
	s.log.Info("review", "osm", m[0], "rating", p.Rating != nil, "chars", utf8.RuneCountInString(p.Opinion))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func reviewError(w http.ResponseWriter, code int, what string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": what})
}

// checkReview checks a signed review (JWT of Mangrove) but its subject; bad names what is wrong
func checkReview(jwt string, now time.Time) (p reviewPayload, bad string) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return p, "jwt"
	}
	head, err1 := base64.RawURLEncoding.DecodeString(parts[0])
	body, err2 := base64.RawURLEncoding.DecodeString(parts[1])
	sig, err3 := base64.RawURLEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return p, "jwt"
	}
	var h struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if json.Unmarshal(head, &h) != nil || h.Alg != "ES256" {
		return p, "jwt"
	}
	key := publicKeyOf(h.Kid)
	if key == nil {
		return p, "key"
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(key, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return p, "signature"
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return p, "jwt"
	}
	for k := range fields {
		if k != "sub" && k != "iat" && k != "rating" && k != "opinion" && k != "metadata" {
			return p, k // actions, pictures: not from this page
		}
	}
	if json.Unmarshal(body, &p) != nil {
		return p, "jwt"
	}
	if p.Rating == nil && strings.TrimSpace(p.Opinion) == "" {
		return p, "empty"
	}
	if p.Rating != nil && (*p.Rating < 0 || *p.Rating > 100 || *p.Rating != math.Trunc(*p.Rating)) {
		return p, "rating"
	}
	if utf8.RuneCountInString(p.Opinion) > opinionMax || !utf8.ValidString(p.Opinion) {
		return p, "opinion"
	}
	if d := now.Sub(time.Unix(p.Iat, 0)); d > reviewIatWindow || d < -reviewIatWindow {
		return p, "iat"
	}
	for k, v := range p.Metadata {
		str, ok := v.(string)
		if !reviewMetadata[k] || !ok || len(str) > 200 {
			return p, "metadata"
		}
		if (k == "nickname" && utf8.RuneCountInString(str) > nicknameMax) || (k == "client_id" && !strings.HasPrefix(str, "https://")) {
			return p, "metadata"
		}
	}
	return p, ""
}

// publicKeyOf: the P-256 key of a PEM (SPKI) as Mangrove writes it in kid, on one line or wrapped; nil for another
func publicKeyOf(pem string) *ecdsa.PublicKey {
	const head, foot = "-----BEGIN PUBLIC KEY-----", "-----END PUBLIC KEY-----"
	i, j := strings.Index(pem, head), strings.Index(pem, foot)
	if i < 0 || j < i {
		return nil
	}
	b64 := strings.Join(strings.Fields(pem[i+len(head):j]), "")
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil
	}
	ek, ok := k.(*ecdsa.PublicKey)
	if !ok || ek.Curve != elliptic.P256() {
		return nil
	}
	return ek
}

// escapeComponent escapes as encodeURIComponent of JavaScript, which the library of Mangrove uses for names in subjects
func escapeComponent(s string) string {
	var b bytes.Buffer
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(string("0123456789abcdef"[c>>4])+string("0123456789abcdef"[c&15])))
		}
	}
	return b.String()
}
