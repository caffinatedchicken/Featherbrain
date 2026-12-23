package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Feed is a channel or a news source the user picked. Level says how Igor
// tells about it: "vent" (popup), "pling", "bawk" or "misc" (quiet).
type Feed struct {
	ID      int       `json:"id"`
	Name    string    `json:"name"`
	Page    string    `json:"page"` // what the user wrote
	URL     string    `json:"url"`  // the feed itself, once found
	Words   string    `json:"words"`
	Level   string    `json:"level"`
	Started bool      `json:"started"`
	Known   []string  `json:"known"`
	Latest  string    `json:"latest"`
	Total   int       `json:"total"` // how many the feed holds now
	Hits    int       `json:"hits"`  // how many of them fit the words
	Checked time.Time `json:"checked"`
	Fails   int       `json:"fails"`
	Detail  string    `json:"detail"`
}

var levels = []string{"vent", "pling", "bawk", "misc"}

type entry struct{ id, title, link, text string }

type xmlLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Text string `xml:",chardata"`
}

type xmlItem struct {
	Title   string    `xml:"title"`
	Links   []xmlLink `xml:"link"`
	GUID    string    `xml:"guid"`
	ID      string    `xml:"id"`
	Desc    string    `xml:"description"`
	Summary string    `xml:"summary"`
}

type xmlFeed struct {
	XMLName xml.Name
	Title   string    `xml:"title"`
	Entries []xmlItem `xml:"entry"`
	Items   []xmlItem `xml:"item"` // RSS 1.0
	Channel struct {
		Title string    `xml:"title"`
		Items []xmlItem `xml:"item"`
	} `xml:"channel"`
}

var (
	reGitHub  = regexp.MustCompile(`(?i)^https?://(?:www\.)?github\.com/([\w.-]+)/([\w.-]+?)(?:\.git)?(?:/(?:releases|tags)?(?:/.*)?)?(?:[?#].*)?$`)
	reMarkup  = regexp.MustCompile(`(?s)<[^>]*>`)
	reLinkTag = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	reYTID    = regexp.MustCompile(`(?:"externalId":"|"channelId":"|/channel/|channel_id=)(UC[\w-]{22})`)
	errNoFeed = errors.New("Igor kan ikke finde et nyhedsfeed på den adresse.")
)

func tidy(s string, n int) string {
	s = strings.Join(strings.Fields(html.UnescapeString(reMarkup.ReplaceAllString(s, " "))), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}

// safeLink lets only ordinary web addresses through. The feed is written by strangers.
func safeLink(base, s string) string {
	b, e := url.Parse(base)
	if e != nil {
		return ""
	}
	u, e := b.Parse(strings.TrimSpace(s))
	if e != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return u.String()
}

func readFeed(base string, b []byte) (name string, out []entry, err error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(cs string, in io.Reader) (io.Reader, error) {
		switch strings.ToLower(cs) {
		case "utf-8", "us-ascii":
			return in, nil
		case "iso-8859-1", "windows-1252", "iso-8859-15", "latin1":
			raw, e := io.ReadAll(in)
			r := make([]rune, len(raw))
			for i, c := range raw {
				r[i] = rune(c)
			}
			return strings.NewReader(string(r)), e
		}
		return nil, errNoFeed
	}
	var f xmlFeed
	if d.Decode(&f) != nil {
		return "", nil, errNoFeed
	}
	switch strings.ToLower(f.XMLName.Local) {
	case "rss", "feed", "rdf":
	default:
		return "", nil, errNoFeed
	}
	name = tidy(f.Channel.Title+" "+f.Title, 80)
	for _, x := range slices.Concat(f.Entries, f.Channel.Items, f.Items) {
		it := entry{title: tidy(x.Title, 160), text: tidy(x.Desc+" "+x.Summary, 4000)}
		for _, l := range x.Links {
			if h := l.Href + l.Text; strings.TrimSpace(h) != "" && (it.link == "" || l.Rel == "alternate") && l.Rel != "enclosure" {
				it.link = safeLink(base, h)
			}
		}
		if it.title == "" {
			it.title = tidy(it.text, 100)
		}
		for _, v := range []string{x.ID, x.GUID, it.link, it.title} {
			if v = strings.TrimSpace(v); v != "" {
				if len(v) > 300 {
					v = v[:300]
				}
				it.id = v
				break
			}
		}
		if it.id != "" && it.title != "" {
			out = append(out, it)
		}
		if len(out) == 200 {
			break
		}
	}
	return name, out, nil
}

// findFeed looks in an ordinary page for the address of its feed.
func findFeed(page, body string) string {
	u, _ := url.Parse(page)
	if u != nil && (u.Hostname() == "youtube.com" || strings.HasSuffix(u.Hostname(), ".youtube.com")) {
		if m := reYTID.FindStringSubmatch(u.String()); m != nil {
			return ytFeed + m[1]
		}
		if m := reYTID.FindStringSubmatch(body); m != nil {
			return ytFeed + m[1]
		}
	}
	for _, t := range reLinkTag.FindAllString(body, 200) {
		a := map[string]string{}
		for _, m := range reAttr.FindAllStringSubmatch(t, -1) {
			a[strings.ToLower(m[1])] = html.UnescapeString(m[2] + m[3])
		}
		if ty := strings.ToLower(a["type"]); strings.Contains(strings.ToLower(a["rel"]), "alternate") && (strings.Contains(ty, "rss+xml") || strings.Contains(ty, "atom+xml")) {
			if l := safeLink(page, a["href"]); l != "" {
				return l
			}
		}
	}
	return ""
}

const ytFeed = "https://www.youtube.com/feeds/videos.xml?channel_id="

// tidyPage makes short forms such as @name and youtube playlists into an address.
func tidyPage(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "@") && !strings.ContainsAny(s, " /") {
		return "https://www.youtube.com/" + s
	}
	if !strings.Contains(s, "://") && strings.Contains(s, ".") {
		s = "https://" + s
	}
	// a program on GitHub: go straight to its list of releases
	if m := reGitHub.FindStringSubmatch(s); m != nil && !strings.HasSuffix(s, ".atom") {
		return "https://github.com/" + m[1] + "/" + m[2] + "/releases.atom"
	}
	if u, e := url.Parse(s); e == nil && strings.HasSuffix(u.Hostname(), "youtube.com") {
		if l := u.Query().Get("list"); l != "" && u.Path == "/playlist" {
			return "https://www.youtube.com/feeds/videos.xml?playlist_id=" + url.QueryEscape(l)
		}
		if m := reYTID.FindStringSubmatch(s); m != nil {
			return ytFeed + m[1]
		}
	}
	return s
}

func download(proxy, u string) (string, []byte, error) {
	c, e := client(proxy)
	if e != nil {
		return "", nil, e
	}
	r, e := http.NewRequestWithContext(context.Background(), "GET", u, nil)
	if e != nil {
		return "", nil, e
	}
	r.Header.Set("User-Agent", "Mozilla/5.0 (compatible; FeatherBrain/"+version+")")
	r.Header.Set("Accept-Language", "en,da;q=0.8")
	if h := r.URL.Hostname(); h == "youtube.com" || h == "www.youtube.com" {
		r.Header.Set("Cookie", "SOCS=CAI") // "no thanks" to all cookies
	}
	a, e := c.Do(r)
	if e != nil {
		return "", nil, errors.New(plain(e))
	}
	defer a.Body.Close()
	if a.StatusCode != 200 {
		return "", nil, fmt.Errorf("siden svarede med %d", a.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(a.Body, 6<<20))
	return a.Request.URL.String(), b, e
}

// fetchFeed returns the feed's own address, so the page is only searched once.
func fetchFeed(proxy, page, feed string) (at, name string, out []entry, err error) {
	at = feed
	if at == "" {
		at = page
	}
	final, b, err := download(proxy, at)
	if err != nil {
		return
	}
	if name, out, err = readFeed(final, b); err == nil || feed != "" {
		return
	}
	if at = findFeed(final, string(b)); at == "" {
		return
	}
	if final, b, err = download(proxy, at); err == nil {
		name, out, err = readFeed(final, b)
	}
	return
}

// matches: at least one word must begin a word in the text; -word must not be there.
// Short words must match whole, so "AI" is not found in "mail" or "aim".
func matches(words, text string) bool {
	split := func(s string) []rune { return []rune(" " + strings.ToLower(s) + " ") }
	t := split(text)
	has := func(w string) bool {
		q := []rune(strings.ToLower(w))
		for i := 1; i+len(q) < len(t); i++ {
			if !slices.Equal(t[i:i+len(q)], q) || letter(t[i-1]) {
				continue
			}
			if len(q) > 3 || !letter(t[i+len(q)]) {
				return true
			}
		}
		return false
	}
	want, found := false, false
	for _, w := range strings.Split(words, ",") {
		w = strings.TrimSpace(w)
		if n := strings.TrimSpace(strings.TrimPrefix(w, "-")); n != w {
			if n != "" && has(n) {
				return false
			}
		} else if w != "" {
			want = true
			found = found || has(w)
		}
	}
	return found || !want
}

func letter(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func (g *Igor) checkFeed(id int) {
	key := fmt.Sprint("f", id)
	if _, on := g.busy.LoadOrStore(key, 1); on {
		return
	}
	defer g.busy.Delete(key)
	g.mu.Lock()
	var page, feed string
	for _, f := range g.s.Feeds {
		if f.ID == id {
			page, feed = f.Page, f.URL
		}
	}
	proxy := g.s.Settings.Proxy
	g.mu.Unlock()
	if page == "" {
		return
	}
	at, name, list, err := fetchFeed(proxy, page, feed)
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := range g.s.Feeds {
		if f := &g.s.Feeds[i]; f.ID == id {
			g.feedResult(f, at, name, list, err)
			g.persist()
		}
	}
}

func (g *Igor) feedResult(f *Feed, at, name string, list []entry, err error) {
	f.Checked = g.now()
	if err != nil {
		f.Fails++
		f.Detail = err.Error()
		if f.Fails == 6 { // some sites say no now and then; only a long silence is worth a word
			n := f.Name
			if n == "" {
				n = f.Page
			}
			g.say("server", "Igor kan ikke få fat i "+n+". Han bliver ved med at prøve.")
		}
		return
	}
	f.Fails, f.Detail, f.URL = 0, "", at
	name = strings.TrimPrefix(name, "Release notes from ")
	if f.Name == "" {
		f.Name = name
		// many papers call their feed "Latest" or "News"; the address tells whose
		if u, e := url.Parse(at); e == nil && name != "" && u.Hostname() != "" && !strings.HasSuffix(u.Hostname(), "youtube.com") {
			f.Name += " (" + strings.TrimPrefix(u.Hostname(), "www.") + ")"
		}
	}
	if f.Name == "" {
		f.Name = f.Page
	}
	var fresh []entry
	ids := []string{}
	f.Total, f.Hits = len(list), 0
	for _, e := range list {
		ids = append(ids, e.id)
		if !matches(f.Words, e.title+" "+e.text) {
			continue
		}
		f.Hits++
		if !slices.Contains(f.Known, e.id) {
			fresh = append(fresh, e)
		}
	}
	for _, k := range f.Known { // keep some old ones: feeds can forget and remember
		if len(ids) >= 400 {
			break
		}
		if !slices.Contains(ids, k) {
			ids = append(ids, k)
		}
	}
	f.Known = ids
	if len(list) > 0 {
		f.Latest = list[0].title
	}
	if !f.Started { // what was there before is not news
		f.Started = true
		return
	}
	slices.Reverse(fresh) // oldest first, so the newest ends on top
	if n := len(fresh); n > 5 && f.Level != "misc" {
		fresh = fresh[n-5:]
	} else if n > 20 {
		fresh = fresh[n-20:]
	}
	for i, e := range fresh {
		sound := ""
		if i == len(fresh)-1 && f.Level != "misc" {
			sound = map[string]string{"vent": "bung", "pling": "pling", "bawk": "bawk"}[f.Level]
		}
		g.tell(Note{Kind: "nyt", Level: f.Level, Text: f.Name + ": " + e.title, URL: e.link}, sound)
	}
}
