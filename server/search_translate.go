package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
)

func (s *Server) searchTranslated(ctx context.Context, w http.ResponseWriter, r *http.Request, rest string) bool {
	args := r.URL.Query()
	args.Del("run")
	var reading map[string]json.RawMessage
	if !s.askTranslator(ctx, w, args, &reading) {
		return true
	}

	if reading == nil {
		routeError(w, http.StatusBadGateway, "failed", "The search service returned an invalid response.")
		return true
	}

	if rest == "search" {
		// The translator marks queries that need additional filtering. Keep
		// those on the full search API, which can apply those filters.
		if string(reading["exact"]) == "false" {
			return false
		}
		args.Set("run", "1")
		var result struct {
			Elements []translatedElement
			Remark   string
		}
		if !s.askTranslator(ctx, w, args, &result) {
			return true
		}
		if result.Elements == nil || result.Remark != "" {
			routeError(w, http.StatusBadGateway, "failed", "Overpass did not return a complete result.")
			return true
		}
		features := make([]map[string]any, 0, len(result.Elements))
		seen := make(map[string]bool)
		var bounds []float64
		for _, element := range result.Elements {
			feature, points := element.feature()
			if feature == nil {
				continue
			}
			id := element.osmID()
			if seen[id] {
				continue
			}
			seen[id] = true
			features = append(features, feature)
			for _, point := range points {
				if bounds == nil {
					bounds = []float64{point[0], point[1], point[0], point[1]}
				} else {
					bounds[0] = math.Min(bounds[0], point[0])
					bounds[1] = math.Min(bounds[1], point[1])
					bounds[2] = math.Max(bounds[2], point[0])
					bounds[3] = math.Max(bounds[3], point[1])
				}
			}
		}
		results := map[string]any{"type": "FeatureCollection", "features": features}
		if bounds != nil {
			results["bbox"] = bounds
		}
		reading["total"], _ = json.Marshal(len(features))
		reading["results"], _ = json.Marshal(results)
	}

	body, _ := json.Marshal(reading)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(translate(body, rest, args.Get("lang")))
	return true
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

type translatedPoint struct {
	Lat, Lon *float64
}

func (p translatedPoint) coordinates() []float64 {
	if p.Lat == nil || p.Lon == nil {
		return nil
	}
	return []float64{*p.Lon, *p.Lat}
}

type translatedElement struct {
	translatedPoint
	Type     string
	ID       int64
	Center   translatedPoint
	Geometry []translatedPoint
	Tags     map[string]string
}

func (e translatedElement) feature() (map[string]any, [][]float64) {
	switch e.Type {
	case "node", "way", "relation":
	default:
		return nil, nil
	}
	coordinates := e.coordinates()
	if coordinates == nil {
		coordinates = e.Center.coordinates()
	}
	var geometry map[string]any
	var points [][]float64
	if coordinates != nil {
		geometry = map[string]any{"type": "Point", "coordinates": coordinates}
		points = [][]float64{coordinates}
	}
	line := make([][]float64, 0, len(e.Geometry))
	for _, p := range e.Geometry {
		if coords := p.coordinates(); coords != nil {
			line = append(line, coords)
		}
	}
	if len(line) > 1 {
		geometry = map[string]any{"type": "LineString", "coordinates": line}
		points = line
	}
	if geometry == nil {
		return nil, nil
	}

	props := map[string]any{"id": e.osmID(), "tags": e.Tags}
	for _, k := range []string{"name", "opening_hours"} {
		if value := e.Tags[k]; value != "" {
			props[k] = value
		}
	}
	for _, k := range []string{"amenity", "shop", "tourism", "leisure", "historic", "natural", "highway", "railway", "public_transport", "building", "landuse", "boundary", "place", "craft", "office", "man_made", "waterway", "route"} {
		if value := e.Tags[k]; value != "" {
			props["type"] = k + "=" + value
			break
		}
	}
	return map[string]any{"type": "Feature", "geometry": geometry, "properties": props}, points
}

func (e translatedElement) osmID() string {
	return fmt.Sprintf("%s/%d", e.Type, e.ID)
}
