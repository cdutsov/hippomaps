package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestSearchPreview(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/translate" || r.URL.Query().Get("q") != "cafés" || r.URL.Query().Has("run") ||
			r.Header.Get("X-API-Key") != "test" || r.Header.Get("Referer") != "https://hippomaps.test/" {
			t.Error("unexpected translator request")
			w.WriteHeader(400)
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
	w := get(s, "/labs/maps/api/search/query?q=caf%C3%A9s&run=1")
	var preview struct {
		Query, Understood string
		Exact             bool
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &preview) != nil ||
		preview.Query != "out;" || preview.Understood != "Cafe" || !preview.Exact {
		t.Fatalf("unexpected preview: %d %s", w.Code, w.Body)
	}
}

func TestSearchNamedPlaceWithTranslatorConfigured(t *testing.T) {
	for _, place := range []struct {
		name, id, point, bounds, outline string
	}{
		{"France", "2202162", "[2.2,46.6]", "[-5,42,8,51]", "[[[-5,48],[2,51],[8,48],[2,42],[-5,48]]]"},
		{"New Jersey", "224951", "[-74.5,40.1]", "[-76,38,-73,42]", "[[[-76,40],[-74,42],[-73,40],[-74,38],[-76,40]]]"},
	} {
		t.Run(place.name, func(t *testing.T) {
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("q") != place.name {
					t.Errorf("unexpected query: %s", r.URL.RawQuery)
				}
				switch r.URL.Path {
				case "/search":
					fmt.Fprintf(w, `{"total":1,"results":{"type":"FeatureCollection","bbox":%s,"features":[{"type":"Feature","geometry":{"type":"Point","coordinates":%s},"properties":{"id":"relation/%s","name":%q,"place":true}}]},"lines":{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"MultiLineString","coordinates":%s},"properties":{"kind":"border"}}]}}`, place.bounds, place.point, place.id, place.name, place.outline)
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer up.Close()
			s := testServer(t, nil, func(c *Config) {
				c.SearchUpstream = up.URL
				c.SearchTranslateURL = up.URL + "/v1/translate"
			})
			w := get(s, "/labs/maps/api/search/search?q="+url.QueryEscape(place.name))
			var result struct {
				Results struct {
					BBox     json.RawMessage
					Features []struct {
						Geometry struct {
							Type        string
							Coordinates json.RawMessage
						}
						Properties struct{ Place bool }
					}
				}
				Lines struct {
					Features []struct {
						Geometry struct {
							Type        string
							Coordinates json.RawMessage
						}
					}
				}
			}
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil ||
				string(result.Results.BBox) != place.bounds || len(result.Results.Features) != 1 || len(result.Lines.Features) != 1 {
				t.Fatalf("expected a marker, outline and map bounds: %d %s", w.Code, w.Body)
			}
			marker, outline := result.Results.Features[0], result.Lines.Features[0].Geometry
			if !marker.Properties.Place || marker.Geometry.Type != "Point" || string(marker.Geometry.Coordinates) != place.point ||
				outline.Type != "MultiLineString" || string(outline.Coordinates) != place.outline {
				t.Fatalf("unexpected marker or outline: %s", w.Body)
			}
		})
	}
}

func TestSearchPreservesFullResultsWithTranslatorConfigured(t *testing.T) {
	for _, tc := range []struct {
		query, result string
	}{
		{
			"national parks in Switzerland",
			`{"total":1,"results":{"type":"FeatureCollection","bbox":[10,46,11,47],"features":[{"type":"Feature","properties":{"id":"relation/8","name":"National park"},"geometry":{"type":"MultiPolygon","coordinates":[[[[10,46],[11,46],[10,47],[10,46]]]]}}]}}`,
		},
		{
			"parks in Bern",
			`{"total":1,"results":{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"id":"way/8","name":"Park"},"geometry":{"type":"Polygon","coordinates":[[[7,46],[8,46],[7,47],[7,46]]]}}]}}`,
		},
		{
			"cafés in Bern",
			`{"total":2,"truncated":true,"results":{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"id":"node/8","type":"amenity=cafe"},"geometry":{"type":"Point","coordinates":[8,47]}}]},"lines":{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"kind":"border"},"geometry":{"type":"LineString","coordinates":[[7,46],[8,47]]}}]}}`,
		},
		{
			"cafés near the Limmat",
			`{"total":1,"results":{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"id":"node/8","type":"amenity=cafe"},"geometry":{"type":"Point","coordinates":[8,47]}}]},"lines":{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"kind":"river"},"geometry":{"type":"LineString","coordinates":[[7,46],[8,47]]}}]}}`,
		},
		{
			"bus 31 Zurich",
			`{"total":2,"results":{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"id":"relation/8","type":"route=bus"},"geometry":{"type":"MultiLineString","coordinates":[[[8,47],[9,47]],[[9,47],[9,48]]]}},{"type":"Feature","properties":{"id":"node/9","name":"Stop"},"geometry":{"type":"Point","coordinates":[8,47]}}]}}`,
		},
	} {
		t.Run(tc.query, func(t *testing.T) {
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("q") != tc.query || r.URL.Query().Get("bbox") != "8,46,9,47" {
					t.Errorf("unexpected search parameters: %s", r.URL.RawQuery)
				}
				switch r.URL.Path {
				case "/search":
					fmt.Fprint(w, tc.result)
				default:
					http.NotFound(w, r)
				}
			}))
			defer up.Close()
			s := testServer(t, nil, func(c *Config) {
				c.SearchUpstream = up.URL
				c.SearchTranslateURL = up.URL + "/v1/translate"
			})
			w := get(s, "/labs/maps/api/search/search?q="+url.QueryEscape(tc.query)+"&bbox=8,46,9,47")
			if w.Code != 200 || w.Body.String() != tc.result {
				t.Fatalf("full search result changed: %d %s", w.Code, w.Body)
			}
		})
	}
}
