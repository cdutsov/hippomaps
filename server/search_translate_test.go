package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearchTranslate(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/translate" || r.URL.Query().Get("q") != "cafés" ||
			r.Header.Get("X-API-Key") != "test" || r.Header.Get("Referer") != "https://hippomaps.test/" {
			t.Error("unexpected translator request")
			w.WriteHeader(400)
			return
		}
		if r.URL.Query().Get("run") == "1" {
			fmt.Fprint(w, `{"elements":[{"type":"node","id":8,"lat":0,"lon":1,"tags":{"amenity":"cafe"}},{"type":"way","id":9,"center":{"lat":47,"lon":8}}]}`)
			return
		}
		fmt.Fprint(w, `{"query":"out;","understood":"Cafe","exact":true}`)
	}))
	defer up.Close()
	s := testServer(t, nil, func(c *Config) {
		c.PublicURL = "https://hippomaps.test"
		c.SearchUpstream = up.URL
		c.SearchTranslateURL = up.URL + "/v1/translate"
		c.OverpassKey = "test"
	})
	w := get(s, "/labs/maps/api/search/query?q=caf%C3%A9s")
	if w.Code != 200 {
		t.Fatalf("preview status %d: %s", w.Code, w.Body)
	}
	w = get(s, "/labs/maps/api/search/search?q=caf%C3%A9s")
	var result struct {
		Query   string
		Total   int
		Results struct {
			Features []struct {
				Geometry   struct{ Coordinates []float64 }
				Properties map[string]any
			}
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil ||
		result.Query != "out;" || result.Total != 2 || len(result.Results.Features) != 2 {
		t.Fatalf("unexpected result: %d %s", w.Code, w.Body)
	}
	node := result.Results.Features[0]
	if node.Properties["id"] != "node/8" || node.Properties["type"] != "amenity=cafe" ||
		len(node.Geometry.Coordinates) != 2 || node.Geometry.Coordinates[0] != 1 || node.Geometry.Coordinates[1] != 0 {
		t.Fatalf("unexpected feature: %+v", node)
	}
}
