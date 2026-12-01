package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeAbout: Overpass with the places of the tests, Wikidata, Wikipedia (de, en, fr) and Mangrove
type fakeAbout struct {
	overpass, web      *httptest.Server
	wikiCalls, mgCalls atomic.Int32
	mgFails, wikiFails atomic.Bool
	lastSub            atomic.Value
	submitted          atomic.Value // the last review sent to Mangrove
	submitRefused      atomic.Bool
}

func newFakeAbout(t *testing.T) *fakeAbout {
	f := &fakeAbout{}
	long := strings.Repeat("Ein Satz über die Stadt am See. ", 40)
	f.web = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/wd" && q.Get("action") == "wbgetentities":
			switch q.Get("ids") {
			case "Q72": // a town with articles in German and English, and one with a bad language
				io.WriteString(w, `{"entities":{"Q72":{"sitelinks":{"dewiki":{"site":"dewiki","title":"Zürich"},"enwiki":{"site":"enwiki","title":"Zurich"},"commonswiki":{"site":"commonswiki","title":"Category:Zürich"},"x/wiki":{"site":"x/wiki","title":"Bad"}}}}}`)
			case "Q5": // only in French
				io.WriteString(w, `{"entities":{"Q5":{"sitelinks":{"frwiki":{"site":"frwiki","title":"Café de Flore"}}}}}`)
			default:
				io.WriteString(w, `{"entities":{}}`)
			}
		case strings.HasPrefix(r.URL.Path, "/wp/"):
			f.wikiCalls.Add(1)
			if f.wikiFails.Load() {
				http.Error(w, "down", 503)
				return
			}
			lang, title, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/wp/"), "/page/summary/")
			text := ""
			switch lang + ":" + title {
			case "de:Zürich":
				text = "Zürich ist eine Stadt. " + long
			case "en:Zurich":
				text = "Zurich is a city."
			case "fr:Café_de_Flore":
				text = "Le Café de Flore est un café."
			case "de:Bank":
				fmt.Fprintf(w, `{"type":"disambiguation","title":"Bank","extract":"Bank steht für:","content_urls":{"desktop":{"page":"https://de.wikipedia.org/wiki/Bank"}}}`)
				return
			default:
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"type":"standard","title":%q,"extract":%q,"content_urls":{"desktop":{"page":"https://%s.wikipedia.org/wiki/%s"}}}`,
				strings.ReplaceAll(title, "_", " "), text, lang, url.PathEscape(title))
		case r.URL.Path == "/mg/submit" && r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			if f.submitRefused.Load() {
				http.Error(w, "Review already exists", 400)
				return
			}
			f.submitted.Store(string(b))
			io.WriteString(w, "true")
		case r.URL.Path == "/mg/reviews":
			f.mgCalls.Add(1)
			f.lastSub.Store(q.Get("sub"))
			if f.mgFails.Load() {
				http.Error(w, "down", 502)
				return
			}
			if !strings.Contains(q.Get("sub"), "q=Caf%C3%A9%20Wolf&") {
				io.WriteString(w, `{"reviews":[]}`)
				return
			}
			// four reviews: a rating alone, two opinions, an abuse report; the newest opinion first
			io.WriteString(w, `{"reviews":[
{"payload":{"iat":1700000000,"rating":100,"opinion":"Sehr lecker.","metadata":{"nickname":"Bruno"}}},
{"payload":{"iat":1750000000,"rating":50}},
{"payload":{"iat":1760000000,"rating":75,"opinion":"<b>Gut</b> und günstig.","metadata":{}}},
{"payload":{"iat":1770000000,"action":"report_abuse","opinion":"spam"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.web.Close)
	f.overpass = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		q := r.PostForm.Get("data")
		var tags map[string]string
		lat, lon := 47.37, 8.54
		switch {
		case strings.Contains(q, "relation(1682248)"): // a town: an article, no reviews
			tags = map[string]string{"boundary": "administrative", "place": "city", "name": "Zürich", "wikidata": "Q72", "wikipedia": "de:Zürich"}
		case strings.Contains(q, "node(1)"): // a café with reviews, an article only in French
			tags = map[string]string{"amenity": "cafe", "name": "Café Wolf", "wikidata": "Q5"}
			lat, lon = 52.441541, 13.59291
		case strings.Contains(q, "node(2)"): // a tag wikipedia alone, a page of meanings
			tags = map[string]string{"amenity": "bank", "name": "Bank", "wikipedia": "de:Bank"}
		case strings.Contains(q, "node(3)"): // nothing
			tags = map[string]string{"shop": "bakery", "name": "Brot"}
		default:
			io.WriteString(w, `{"elements":[]}`)
			return
		}
		b, _ := json.Marshal(tags)
		fmt.Fprintf(w, `{"elements":[{"type":"node","lat":%v,"lon":%v,"tags":%s}]}`, lat, lon, b)
	}))
	t.Cleanup(f.overpass.Close)
	return f
}

func aboutServer(t *testing.T, f *fakeAbout) *Server {
	s := testServer(t, nil, func(c *Config) {
		c.OverpassURL = f.overpass.URL
		c.WikidataAPI, c.WikipediaAPI, c.MangroveAPI = f.web.URL+"/wd", f.web.URL+"/wp/%s", f.web.URL+"/mg"
	})
	s.client = f.web.Client()
	return s
}

func aboutGet(t *testing.T, s *Server, q string) aboutAnswer {
	t.Helper()
	w := get(s, "/labs/maps/api/about?"+q)
	var a aboutAnswer
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil {
		t.Fatalf("%s: %d %s", q, w.Code, w.Body.String())
	}
	return a
}

func TestAbout(t *testing.T) {
	f := newFakeAbout(t)
	s := aboutServer(t, f)

	// a town in the language of the page, cut after a sentence; no reviews for towns
	a := aboutGet(t, s, "osm=relation/1682248&lang=de")
	if a.Wiki == nil || a.Wiki.Lang != "de" || a.Wiki.Title != "Zürich" || a.Wiki.URL != "https://de.wikipedia.org/wiki/Z%C3%BCrich" ||
		!strings.HasPrefix(a.Wiki.Text, "Zürich ist eine Stadt.") || !strings.HasSuffix(a.Wiki.Text, ".") || len([]rune(a.Wiki.Text)) > wikiTextMax {
		t.Errorf("town in German: %+v", a.Wiki)
	}
	if a.Reviews != nil || f.mgCalls.Load() != 0 {
		t.Errorf("reviews of a town: %+v, %d calls", a.Reviews, f.mgCalls.Load())
	}
	// in English; in Italian, which Wikipedia does not have: the language of the tag wikipedia
	if a := aboutGet(t, s, "osm=relation/1682248&lang=en"); a.Wiki == nil || a.Wiki.Text != "Zurich is a city." {
		t.Errorf("town in English: %+v", a.Wiki)
	}
	if a := aboutGet(t, s, "osm=relation/1682248&lang=it"); a.Wiki == nil || a.Wiki.Lang != "de" {
		t.Errorf("town in Italian: %+v", a.Wiki)
	}
	// kept: no new calls of Wikipedia
	n := f.wikiCalls.Load()
	aboutGet(t, s, "osm=relation/1682248&lang=de")
	if f.wikiCalls.Load() != n {
		t.Errorf("Wikipedia asked again")
	}

	// a café with an article in French only: none on a page in German (no tag wikipedia, no English), the French one on a
	// page in French; its reviews from its name and location
	if a := aboutGet(t, s, "osm=node/1&lang=fr"); a.Wiki == nil || a.Wiki.Lang != "fr" || a.Wiki.Text != "Le Café de Flore est un café." {
		t.Errorf("café article in French: %+v", a.Wiki)
	}
	a = aboutGet(t, s, "osm=node/1&lang=de")
	if a.Wiki != nil {
		t.Errorf("café article in German: %+v", a.Wiki)
	}
	if sub, _ := f.lastSub.Load().(string); sub != "geo:52.44154,13.59291?q=Caf%C3%A9%20Wolf&u=50" {
		t.Errorf("subject: %q", sub)
	}
	r := a.Reviews
	// 100, 50, 75: 5, 3 and 4 stars, a mean of 4; the abuse report left out; the newest opinion first, the text as written
	if r == nil || r.Count != 3 || r.Rated != 3 || r.Stars != 4 || len(r.Items) != 2 ||
		r.Items[0].Text != "<b>Gut</b> und günstig." || r.Items[0].Stars != 4 || r.Items[0].By != "" || r.Items[0].Date != "2025-10-09" ||
		r.Items[1].By != "Bruno" || r.Items[1].Stars != 5 ||
		r.URL != "https://mangrove.reviews/list?sub="+url.QueryEscape("geo:52.44154,13.59291?q=Caf%C3%A9%20Wolf&u=50") {
		t.Errorf("café reviews: %+v", r)
	}

	// a page of meanings: nothing; no article, no reviews: nothing
	if a := aboutGet(t, s, "osm=node/2&lang=de"); a.Wiki != nil || a.Reviews != nil {
		t.Errorf("bank: %+v %+v", a.Wiki, a.Reviews)
	}
	if a := aboutGet(t, s, "osm=node/3&lang=de"); a.Wiki != nil || a.Reviews != nil {
		t.Errorf("bakery: %+v %+v", a.Wiki, a.Reviews)
	}
	if a := aboutGet(t, s, "osm=node/99"); a.Wiki != nil || a.Reviews != nil {
		t.Errorf("no place: %+v", a)
	}

	// Mangrove and Wikipedia down: an answer without them (not kept)
	s2 := aboutServer(t, f)
	f.mgFails.Store(true)
	f.wikiFails.Store(true)
	if a := aboutGet(t, s2, "osm=node/1&lang=fr"); a.Wiki != nil || a.Reviews != nil {
		t.Errorf("down: %+v", a)
	}
	f.mgFails.Store(false)
	f.wikiFails.Store(false)
	if a := aboutGet(t, s2, "osm=node/1&lang=fr"); a.Wiki == nil || a.Reviews == nil {
		t.Errorf("up again: %+v", a)
	}

	for _, q := range []string{"osm=node/0", "osm=foo/1", "osm=node/1&lang=../x", "osm=node/1&lang=DE", ""} {
		if w := get(s, "/labs/maps/api/about?"+q); w.Code != 400 {
			t.Errorf("%q: %d", q, w.Code)
		}
	}
}

func TestCutText(t *testing.T) {
	for _, c := range []struct {
		in       string
		max      int
		sentence bool
		want     string
	}{
		{"Short.", 10, true, "Short."},
		{"One two. Three four five six.", 20, true, "One two."},
		{"One two three four five six", 20, false, "One two three four…"},
		{"日本の都市。東京の北にある。とても大きい町です", 14, true, "日本の都市。東京の北にある。"},
	} {
		if got := cutText(c.in, c.max, c.sentence); got != c.want {
			t.Errorf("cutText(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
	if starsOf(0) != 1 || starsOf(25) != 2 || starsOf(80) != 4 || starsOf(100) != 5 {
		t.Error("stars")
	}
}
