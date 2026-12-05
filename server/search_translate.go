package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func (s *Server) searchPreview(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	args := r.URL.Query()
	args.Del("run")
	var reading map[string]json.RawMessage
	if !s.askTranslator(ctx, w, args, &reading) {
		return
	}
	if reading == nil {
		routeError(w, http.StatusBadGateway, "failed", "The search service returned an invalid response.")
		return
	}

	body, _ := json.Marshal(reading)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(translate(body, "query", args.Get("lang")))
}

func (s *Server) askTranslator(ctx context.Context, w http.ResponseWriter, args url.Values, dst any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.SearchTranslateURL+"?"+args.Encode(), nil)
	if err != nil {
		routeError(w, http.StatusBadGateway, "failed", "The search service is misconfigured.")
		return false
	}
	req.Header.Set("X-API-Key", s.cfg.OverpassKey)
	req.Header.Set("Referer", strings.TrimRight(s.cfg.PublicURL, "/")+"/")
	req.Header.Set("User-Agent", s.cfg.UserAgent)
	resp, err := s.searchClient.Do(req)
	if err != nil {
		routeError(w, http.StatusBadGateway, "failed", "The search service did not respond.")
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var problem struct{ Error, Message string }
		json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&problem)
		if retry := resp.Header.Get("Retry-After"); retry != "" {
			w.Header().Set("Retry-After", retry)
		}
		if problem.Error == "needs_location" {
			problem.Error = "need_location"
		}
		if problem.Message == "" {
			problem.Message = "The search failed. Please try again."
		}
		routeError(w, resp.StatusCode, problem.Error, problem.Message)
		return false
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(dst); err != nil {
		routeError(w, http.StatusBadGateway, "failed", "The search service returned an invalid response.")
		return false
	}
	return true
}
