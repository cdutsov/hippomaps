package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// About a place for its page (GET {base}/api/about?osm=node/123&lang=de):
//
//	wiki     the summary of its article on Wikipedia (CC BY-SA 4.0), in the language of the page when Wikipedia has
//	         one, else in the language of the tag wikipedia, else in English; the article is that of the item of
//	         Wikidata of the place (wikidata), else the one of its tag wikipedia
//	reviews  the reviews of Mangrove (CC BY 4.0, mangrove.reviews): open reviews of places, written in MapComplete and
//	         other apps; those of a place are found by its name and its location. Not for towns, regions and borders.
//
// The tags come from Overpass, as for /api/place. Summaries are kept a day, reviews three hours.

var (
	langRe     = regexp.MustCompile(`^[a-z]{2,3}$`)
	wikiTagRe  = regexp.MustCompile(`^([a-z]{2,3}(?:-[a-z]{2,8})?):(.{1,250})$`)
	wikiLangRe = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z]{2,8})?$`)
)

type aboutAnswer struct {
	Wiki    *wikiSummary `json:"wiki,omitempty"`
	Reviews *reviewsOf   `json:"reviews,omitempty"`
	Sub     string       `json:"sub,omitempty"` // the subject of a review of the place on Mangrove; none: it gets no reviews
}

type wikiSummary struct {
	Lang  string `json:"lang"`
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url"`
}

type reviewsOf struct {
	Count int          `json:"count"`           // reviews with a rating or an opinion
	Stars float64      `json:"stars,omitempty"` // the mean of the ratings, 1 to 5 in halves; 0: none rated
	Rated int          `json:"rated,omitempty"` // reviews with a rating
	URL   string       `json:"url"`             // the reviews on mangrove.reviews
	Items []reviewItem `json:"items"`           // the latest with an opinion, at most reviewsShown
}

type reviewItem struct {
	Stars int    `json:"stars,omitempty"` // 1 to 5; 0: no rating
	Text  string `json:"text"`
	By    string `json:"by,omitempty"`
	Date  string `json:"date"` // YYYY-MM-DD
}

const (
	reviewsShown   = 3
	reviewTextMax  = 600 // letters of a review shown
	wikiTextMax    = 700 // letters of a summary shown, cut after a sentence
	reviewRadius   = 50  // metres around a place in which a review names it (Mangrove adds the radius of the review)
	reviewsKept    = 3 * time.Hour
	summariesKept  = 24 * time.Hour
	aboutUpstreams = 8 * time.Second
)

// aboutState: summaries and reviews kept
type aboutState struct {
	wiki, reviews *memo
}

func newAboutState() *aboutState {
	return &aboutState{wiki: newMemo(16<<20, summariesKept), reviews: newMemo(8<<20, reviewsKept)}
}

func (s *Server) about(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	m := osmIDRe.FindStringSubmatch(q.Get("osm"))
	lang := q.Get("lang")
	if m == nil || (lang != "" && !langRe.MatchString(lang)) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if lang == "" {
		lang = "en"
	}
	if !s.placesPerIP.allow(visitor(r), time.Now()) {
		http.Error(w, "too many places", http.StatusTooManyRequests)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	p, err := s.placeTags(ctx, m[0])
	if err != nil {
		s.log.Warn("about failed", "osm", m[0], "err", err)
		http.Error(w, "upstream", http.StatusBadGateway)
		return
	}
	a := &aboutAnswer{}
	if p != nil && s.reviewable(p) {
		a.Sub = reviewSubject(p.Tags["name"], p.Lat, p.Lon)
	}
	if p != nil {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, aboutUpstreams)
			defer cancel()
			ws, err := s.wikiOf(c, p.Tags, lang)
			if err != nil {
				s.log.Warn("wikipedia failed", "osm", m[0], "err", err)
			}
			a.Wiki = ws
		}()
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, aboutUpstreams)
			defer cancel()
			rs, err := s.reviewsAt(c, p)
			if err != nil {
				s.log.Warn("mangrove failed", "osm", m[0], "err", err)
			}
			a.Reviews = rs
		}()
		wg.Wait()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	json.NewEncoder(w).Encode(a)
}

// wikiOf is the summary of the article of a place, nil when it has none
func (s *Server) wikiOf(ctx context.Context, t map[string]string, lang string) (*wikiSummary, error) {
	if s.cfg.WikipediaAPI == "" {
		return nil, nil
	}
	tagLang, tagTitle := "", ""
	if m := wikiTagRe.FindStringSubmatch(t["wikipedia"]); m != nil {
		tagLang, tagTitle = m[1], strings.TrimSpace(m[2])
	}
	item := t["wikidata"]
	if !qidRe.MatchString(item) {
		item = ""
	}
	if item == "" && tagTitle == "" {
		return nil, nil
	}
	// the languages to try, in order
	langs := []string{lang}
	for _, l := range []string{tagLang, "en"} {
		if l != "" && !contains(langs, l) {
			langs = append(langs, l)
		}
	}
	wl, title := "", ""
	if item != "" {
		links, err := s.sitelinks(ctx, item)
		if err != nil {
			return nil, err
		}
		for _, l := range langs {
			if links[l] != "" {
				wl, title = l, links[l]
				break
			}
		}
	}
	if title == "" && tagTitle != "" {
		wl, title = tagLang, tagTitle
	}
	if title == "" {
		return nil, nil
	}
	return s.summary(ctx, wl, title)
}

// sitelinks are the titles of the articles of an item of Wikidata by language (de: "Zürich"); kept
func (s *Server) sitelinks(ctx context.Context, item string) (map[string]string, error) {
	key := "links:" + item
	if v, ok := s.abouts.wiki.get(key); ok {
		var links map[string]string
		if json.Unmarshal(v, &links) == nil {
			return links, nil
		}
	}
	q := url.Values{"action": {"wbgetentities"}, "ids": {item}, "props": {"sitelinks"}, "format": {"json"}}
	var d struct {
		Entities map[string]struct {
			Sitelinks map[string]struct {
				Site  string `json:"site"`
				Title string `json:"title"`
			} `json:"sitelinks"`
		} `json:"entities"`
	}
	if err := s.getJSON(ctx, s.cfg.WikidataAPI+"?"+q.Encode(), &d); err != nil {
		return nil, err
	}
	links := map[string]string{}
	for site, l := range d.Entities[item].Sitelinks {
		lang, ok := strings.CutSuffix(site, "wiki")
		if !ok || l.Title == "" {
			continue
		}
		lang = strings.ReplaceAll(lang, "_", "-")
		if wikiLangRe.MatchString(lang) {
			links[lang] = l.Title
		}
	}
	if v, err := json.Marshal(links); err == nil {
		s.abouts.wiki.put(key, v)
	}
	return links, nil
}

// summary is the summary of an article (the REST API of Wikipedia); nil for a page that lists meanings or has no text
func (s *Server) summary(ctx context.Context, lang, title string) (*wikiSummary, error) {
	if !wikiLangRe.MatchString(lang) {
		return nil, nil
	}
	key := "sum:" + lang + ":" + title
	if v, ok := s.abouts.wiki.get(key); ok {
		if len(v) == 0 {
			return nil, nil
		}
		var ws wikiSummary
		if json.Unmarshal(v, &ws) == nil {
			return &ws, nil
		}
	}
	u := fmt.Sprintf(s.cfg.WikipediaAPI, lang) + "/page/summary/" + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
	var d struct {
		Type        string `json:"type"`
		Title       string `json:"title"`
		Extract     string `json:"extract"`
		ContentURLs struct {
			Desktop struct {
				Page string `json:"page"`
			} `json:"desktop"`
		} `json:"content_urls"`
	}
	if err := s.getJSON(ctx, u, &d); err != nil {
		if strings.Contains(err.Error(), "HTTP 404") { // no such article (any more)
			s.abouts.wiki.put(key, nil)
			return nil, nil
		}
		return nil, err
	}
	page := d.ContentURLs.Desktop.Page
	text := cutText(strings.TrimSpace(d.Extract), wikiTextMax, true)
	if d.Type == "disambiguation" || text == "" || !strings.HasPrefix(page, "https://"+lang+".wikipedia.org/") {
		s.abouts.wiki.put(key, nil)
		return nil, nil
	}
	ws := &wikiSummary{Lang: lang, Title: d.Title, Text: text, URL: page}
	if v, err := json.Marshal(ws); err == nil {
		s.abouts.wiki.put(key, v)
	}
	return ws, nil
}

// noReviews: places that get no reviews (towns, regions, borders, roads)
func noReviews(t map[string]string) bool {
	return t["name"] == "" || t["place"] != "" || t["boundary"] != "" || t["highway"] != "" || t["type"] == "boundary" ||
		t["landuse"] != "" || t["natural"] != "" || t["waterway"] != ""
}

// reviewable: a place that gets reviews on Mangrove; its name fits a subject (100 bytes)
func (s *Server) reviewable(p *osmPlace) bool {
	name := strings.TrimSpace(p.Tags["name"])
	return s.cfg.MangroveAPI != "" && !noReviews(p.Tags) && len(name) <= 100 && (p.Lat != 0 || p.Lon != 0)
}

// reviewSubject is the subject of Mangrove for a place: geo:lat,lon?q=name&u=radius, the name escaped as the library of
// Mangrove does (escapeGeoSub), so a review written here has the subject asked for
func reviewSubject(name string, lat, lon float64) string {
	return fmt.Sprintf("geo:%.5f,%.5f?q=%s&u=%d", lat, lon, escapeComponent(strings.TrimSpace(name)), reviewRadius)
}

// reviewsAt are the reviews of a place on Mangrove; nil when it has none
func (s *Server) reviewsAt(ctx context.Context, p *osmPlace) (*reviewsOf, error) {
	if !s.reviewable(p) {
		return nil, nil
	}
	sub := reviewSubject(p.Tags["name"], p.Lat, p.Lon)
	if v, ok := s.abouts.reviews.get(sub); ok {
		if len(v) == 0 {
			return nil, nil
		}
		var rs reviewsOf
		if json.Unmarshal(v, &rs) == nil {
			return &rs, nil
		}
	}
	q := url.Values{"sub": {sub}, "limit": {"100"}}
	var d struct {
		Reviews []struct {
			Payload struct {
				Action   string   `json:"action"`
				Iat      int64    `json:"iat"`
				Rating   *float64 `json:"rating"`
				Opinion  string   `json:"opinion"`
				Metadata struct {
					Nickname string `json:"nickname"`
				} `json:"metadata"`
			} `json:"payload"`
		} `json:"reviews"`
	}
	if err := s.getJSON(ctx, strings.TrimRight(s.cfg.MangroveAPI, "/")+"/reviews?"+q.Encode(), &d); err != nil {
		return nil, err
	}
	rs := &reviewsOf{URL: "https://mangrove.reviews/list?" + url.Values{"sub": {sub}}.Encode(), Items: []reviewItem{}}
	sum := 0.0
	var items []reviewItem
	var times []int64
	for _, r := range d.Reviews {
		pl := r.Payload
		if pl.Action != "" { // abuse reports, deletions, claims
			continue
		}
		text := cutText(strings.TrimSpace(pl.Opinion), reviewTextMax, false)
		if pl.Rating == nil && text == "" {
			continue
		}
		rs.Count++
		it := reviewItem{Text: text, By: cutText(strings.TrimSpace(pl.Metadata.Nickname), 50, false), Date: time.Unix(pl.Iat, 0).UTC().Format("2006-01-02")}
		if pl.Rating != nil && *pl.Rating >= 0 && *pl.Rating <= 100 {
			it.Stars = starsOf(*pl.Rating)
			sum += *pl.Rating
			rs.Rated++
		}
		if text != "" {
			items = append(items, it)
			times = append(times, pl.Iat)
		}
	}
	if rs.Count == 0 {
		s.abouts.reviews.put(sub, nil)
		return nil, nil
	}
	if rs.Rated > 0 {
		// Mangrove keeps 0 to 100 for one to five stars (0 = 1, 25 = 2, ... 100 = 5); the mean in halves
		mean := 1 + sum/float64(rs.Rated)/25
		rs.Stars = float64(int(mean*2+0.5)) / 2
	}
	idx := make([]int, len(items))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return times[idx[a]] > times[idx[b]] })
	for _, i := range idx {
		if len(rs.Items) == reviewsShown {
			break
		}
		rs.Items = append(rs.Items, items[i])
	}
	if v, err := json.Marshal(rs); err == nil {
		s.abouts.reviews.put(sub, v)
	}
	return rs, nil
}

// starsOf: a rating of Mangrove (0 to 100) as one to five stars
func starsOf(r float64) int { return 1 + int(r/25+0.5) }

// cutText cuts a text to at most max letters: after the last sentence that fits (sentence), else at a space, with "…"
func cutText(s string, max int, sentence bool) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)[:max]
	cut := string(r)
	if sentence {
		if i := strings.LastIndexAny(cut, ".!?。"); i > max/3 {
			_, n := utf8.DecodeRuneInString(cut[i:])
			return cut[:i+n]
		}
	}
	if i := strings.LastIndex(cut, " "); i > max/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:") + "…"
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
