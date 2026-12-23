package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReminders(t *testing.T) {
	now := time.Date(2026, 12, 23, 18, 45, 0, 0, time.Local) // a Wednesday
	for _, c := range [][4]string{
		{"tandlæge torsdag 10", "tandlæge", "2026-12-24 10:00", ""},
		{"tandlæge onsdag 10", "tandlæge", "2026-12-30 10:00", ""},
		{"læse i dag", "læse", "2026-12-23 19:45", ""},
		{"I morgen kl 14:30 ring til banken", "ring til banken", "2026-12-24 14:30", ""},
		{"kl 8 ring til Bo i morgen", "ring til Bo", "2026-12-24 08:00", ""},
		{"te om 20 min", "te", "2026-12-23 19:05", ""},
		{"om en time drikke vand", "drikke vand", "2026-12-23 19:45", ""},
		{"hver dag kl 8 vande planten", "vande planten", "2026-12-24 08:00", "dag"},
		{"skrald hver mandag 7", "skrald", "2026-12-28 07:00", "uge"},
		{"24/12 kl 9 rødkål", "rødkål", "2026-12-24 09:00", ""},
		{"fødselsdag 4/1", "fødselsdag", "2027-01-04 10:00", ""},
		{"skifte 2 filtre på fredag", "skifte 2 filtre", "2026-12-25 10:00", ""},
		{"kl. 21 slukke", "slukke", "2026-12-23 21:00", ""},
		{"læse 30 sider i aften", "læse 30 sider", "2026-12-23 20:00", ""},
	} {
		x, at, r, e := parseReminder(c[0], now)
		if e != nil || x != c[1] || at.Format("2006-01-02 15:04") != c[2] || r != c[3] {
			t.Errorf("%q => %q %v %q %v", c[0], x, at, r, e)
		}
	}
	for _, c := range []string{"", "læse", "i morgen", "x 31/2", "x i dag kl 9", "x torsdag 25", "mandagsmøde", "x 1/13"} {
		if x, at, _, e := parseReminder(c, now); e == nil {
			t.Errorf("%q should fail, got %q %v", c, x, at)
		}
	}
}

func TestPrice(t *testing.T) {
	for _, c := range []struct {
		page string
		p    float64
		cur  string
	}{
		{`<script type="application/ld+json">{"@graph":[{"@type":"BreadcrumbList"},{"@type":"Product","name":"Yerba &amp; te","offers":{"@type":"Offer","price":"39,95","priceCurrency":"DKK"}}]}</script>`, 39.95, "DKK"},
		{`<script type="application/ld+json">[{"@type":["Product"],"name":"A","offers":[{"price":12.5,"priceCurrency":"EUR"},{"price":9,"priceCurrency":"EUR"}]}]</script><script type="application/ld+json">{"@type":"Product","offers":{"price":1}}</script>`, 9, "EUR"},
		{`<script type="application/ld+json">{"@type":"Product","offers":{"@type":"AggregateOffer","lowPrice":"1.234,50","priceCurrency":"PLN"}}</script>`, 1234.5, "PLN"},
		{`<title>Cake</title><meta property="product:price:amount" content="19.90"><meta property="product:price:currency" content="usd">`, 19.9, "USD"},
		{`<span content="8.40" itemprop="price"></span><meta itemprop='priceCurrency' content='EUR'>`, 8.4, "EUR"},
	} {
		o, e := readPrice(c.page)
		if e != nil || o.Price != c.p || o.Currency != c.cur {
			t.Errorf("%+v %v want %v %s", o, e, c.p, c.cur)
		}
	}
	for _, p := range []string{"", "<b>$12.00</b>", `<script type="application/ld+json">{bad</script>`, `<script type="application/ld+json">{"@type":"Product","offers":null}</script>`} {
		if o, e := readPrice(p); e == nil {
			t.Errorf("guessed %+v from %q", o, p)
		}
	}
}

func newIgor(t *testing.T) (*Igor, *time.Time) {
	now := time.Date(2026, 12, 23, 18, 45, 0, 0, time.Local)
	p := filepath.Join(t.TempDir(), "s.json")
	s, _ := load(p)
	return &Igor{path: p, s: s, now: func() time.Time { return now }}, &now
}

func TestServerAlarm(t *testing.T) {
	g, now := newIgor(t)
	s := &Server{Name: "Ampache"}
	bad := errors.New("ingen svar i tide")
	step := func(e error) int {
		*now = now.Add(5 * time.Minute)
		g.serverResult(s, "svarer", time.Time{}, e)
		return len(g.s.Notes)
	}
	for i, c := range []struct {
		e error
		n int
	}{{nil, 0}, {bad, 0}, {nil, 0}, {bad, 0}, {bad, 1}, {bad, 1}, {nil, 2}, {nil, 2}} {
		if n := step(c.e); n != c.n {
			t.Fatalf("step %d: %d notes, want %d", i, n, c.n)
		}
	}
	g.serverResult(s, "ok", now.Add(48*time.Hour), nil)
	g.serverResult(s, "ok", now.Add(48*time.Hour), nil)
	if len(g.s.Notes) != 3 {
		t.Fatal("certificate should be mentioned once")
	}
}

func TestPriceAlarm(t *testing.T) {
	g, now := newIgor(t)
	it := &Item{Name: "Yerba", Target: 40}
	day := func(p float64, cur string) int {
		*now = now.Add(24 * time.Hour)
		g.priceResult(it, offer{Price: p, Currency: cur}, nil)
		return len(g.s.Notes)
	}
	for i, c := range []struct {
		p   float64
		cur string
		n   int
	}{{50, "DKK", 0}, {49, "DKK", 0}, {5, "EUR", 0}, {39, "DKK", 1}, {39, "DKK", 1}, {60, "DKK", 1}, {39, "DKK", 2}, {41, "DKK", 2}, {41, "DKK", 2}, {30, "DKK", 3}} {
		if n := day(c.p, c.cur); n != c.n {
			t.Fatalf("day %d: %d notes, want %d", i, n, c.n)
		}
	}
	if !strings.Contains(g.s.Notes[2].Text, "billigste") {
		t.Fatal(g.s.Notes[2].Text)
	}
}

func TestReminderFiresLateAndRepeats(t *testing.T) {
	g, now := newIgor(t)
	g.s.Reminders = []Reminder{{1, "te", now.Add(-50 * time.Hour), "dag"}, {2, "bog", now.Add(-time.Minute), ""}}
	g.reminders()
	g.reminders()
	if len(g.s.Notes) != 2 || len(g.s.Reminders) != 1 || !g.s.Reminders[0].At.After(*now) || !strings.Contains(g.s.Notes[0].Text, "sov") {
		t.Fatalf("%+v %+v", g.s.Notes, g.s.Reminders)
	}
	s, e := load(g.path)
	if e != nil || len(s.Notes) != 2 {
		t.Fatal("not saved", e)
	}
}

func TestOnlyOwnPage(t *testing.T) {
	g, _ := newIgor(t)
	h := g.handler("127.0.0.1:3690")
	for _, c := range []struct {
		m, host, origin, x string
		code               int
	}{
		{"GET", "127.0.0.1:3690", "", "", 200}, {"GET", "evil.example", "", "", 403},
		{"POST", "127.0.0.1:3690", "http://127.0.0.1:3690", "1", 200},
		{"POST", "127.0.0.1:3690", "https://evil.example", "1", 403}, {"POST", "127.0.0.1:3690", "http://127.0.0.1:3690", "", 403},
	} {
		p, b := "/api/state", ""
		if c.m == "POST" {
			p, b = "/api/husk", `{"text":"te om 5 min"}`
		}
		r := httptest.NewRequest(c.m, "http://"+c.host+p, strings.NewReader(b))
		r.Header.Set("Origin", c.origin)
		r.Header.Set("X-Igor", c.x)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.code {
			t.Errorf("%+v got %d", c, w.Code)
		}
	}
}

func TestRealFetch(t *testing.T) {
	up := true
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte(`<meta property="og:price:amount" content="39.00"><meta property="og:price:currency" content="DKK"><title>Pajarito</title>`))
	}))
	defer sv.Close()
	o, e := fetchOffer("", sv.URL)
	if e != nil || o.Price != 39 || o.Name != "Pajarito" {
		t.Fatal(o, e)
	}
	if _, e := fetchOffer("socks5://127.0.0.1:1", sv.URL); e == nil {
		t.Fatal("dead proxy must not fall back to a direct connection")
	}
	if _, _, e := probe("", sv.URL); e != nil {
		t.Fatal(e)
	}
	up = false
	if _, _, e := probe("", sv.URL); e == nil {
		t.Fatal("503 is not up")
	}
}

func TestNudgeOnce(t *testing.T) {
	g, now := newIgor(t)
	rings := 0
	g.ring = func(string, int) { rings++ }
	step := func(d time.Duration, want int) {
		t.Helper()
		*now = now.Add(d)
		g.nudge()
		g.reminders()
		if rings != want {
			t.Fatalf("%d knocks, want %d", rings, want)
		}
	}
	g.s.Reminders = []Reminder{{1, "te", now.Add(time.Minute), ""}}
	step(0, 0)
	step(time.Minute, 1)
	step(9*time.Minute, 1)
	step(time.Minute, 2)
	step(time.Hour, 2)
	g.s.Reminders = []Reminder{{2, "mate", now.Add(time.Minute), ""}}
	step(time.Minute, 3)
	g.act("set", map[string]string{"id": "0"})
	step(time.Hour, 3)
	g.s.Settings.Sound = false
	g.s.Reminders = []Reminder{{3, "bog", now.Add(time.Minute), ""}}
	step(time.Minute, 3)
}

func TestOldFileGetsSound(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(p, []byte(`{"next":5,"settings":{"morning":false,"hour":7,"ntfy":"","proxy":""}}`), 0600)
	s, e := load(p)
	if e != nil || !s.Settings.Sound || s.Settings.Morning || s.Settings.Hour != 7 || s.Settings.Volume != 75 {
		t.Fatalf("%+v %v", s.Settings, e)
	}
}

func TestPopupNote(t *testing.T) {
	g, now := newIgor(t)
	g.s.Reminders = []Reminder{{901, "te", *now, ""}, {902, "bog", *now, ""}}
	g.reminders()
	n, more, ok := g.waiting()
	if !ok || more != 1 || n.Text != "te" {
		t.Fatal(n, more, ok)
	}
	g.act("igen", map[string]string{"id": fmt.Sprint(n.ID)})
	if n, more, _ = g.waiting(); more != 0 || n.Text != "bog" || len(g.s.Reminders) != 1 {
		t.Fatal(n, more, g.s.Reminders)
	}
	g.demo = *now
	n, _, _ = g.waiting()
	g.act("set", map[string]string{"id": fmt.Sprint(n.ID)})
	if n, _, ok = g.waiting(); !ok || n.Text != "bog" {
		t.Fatal("the trial must not answer a real reminder")
	}
	g.s.Settings.Popup = false
	if _, _, ok = g.waiting(); ok {
		t.Fatal("turned off")
	}
	for d, w := range map[time.Duration]string{-time.Second: "T+ 00:00", 207 * time.Second: "T+ 03:27", 3727 * time.Second: "T+ 1:02:07", 90061 * time.Second: "T+ 1d 01:01:01"} {
		if tplus(d) != w {
			t.Error(d, tplus(d))
		}
	}
}

func TestSportsNeverCrash(t *testing.T) {
	for s := range scenes {
		for i := 0; i < 60; i++ {
			sceneFrame(s, float64(i)*0.173, 0.5)
		}
	}
}

func TestVolume(t *testing.T) {
	loudest := func(v int) (m int) {
		w := makeSound("bung", v)
		for i := 44; i < len(w); i += 2 {
			m = max(m, int(int16(uint16(w[i])|uint16(w[i+1])<<8)))
		}
		return
	}
	if a, b, c := loudest(0), loudest(50), loudest(100); a != 0 || b < 5000 || c < 30000 {
		t.Fatal(a, b, c)
	}
	g, now := newIgor(t)
	heard := -1
	g.ring = func(_ string, v int) { heard = v }
	g.act("klonk", map[string]string{"volume": "40"})
	g.act("ops", map[string]string{"sound": "true", "hour": "9"})
	g.s.Reminders = []Reminder{{901, "te", *now, ""}}
	heard = -1
	g.reminders()
	if heard != 40 {
		t.Fatal("saving the settings must keep the volume, got", heard)
	}
	if _, e := g.act("klonk", map[string]string{"volume": "101"}); e == nil {
		t.Fatal("101")
	}
}

func TestIgorGetsTired(t *testing.T) {
	for d, want := range map[time.Duration]int{0: 2, 9 * time.Minute: 2, 10 * time.Minute: 5, 15 * time.Minute: 6, 30 * time.Minute: 7, time.Hour: 8, 23 * time.Hour: 8, 25 * time.Hour: 9} {
		if got := sceneFor(2, d); got != want {
			t.Error(d, got, want)
		}
	}
}

func TestReadFeeds(t *testing.T) {
	atom := `<?xml version="1.0"?><feed xmlns:yt="x" xmlns="http://www.w3.org/2005/Atom"><link rel="self" href="s"/><title>Te-manden</title><entry><id>yt:video:A</id><yt:videoId>A</yt:videoId><title>Ripe &amp; r&#229;</title><link rel="alternate" href="https://www.youtube.com/watch?v=A"/></entry></feed>`
	rss := "<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><rss><channel><title>Avisen</title><link>https://a.dk</link><item><title><![CDATA[K\xf8d <b>og</b> \xe6g]]></title><link>/x</link><description>om Kimsufi&nbsp;her</description></item><item><title>ond</title><link>javascript:alert(1)</link><guid>2</guid></item></channel></rss>"
	n, e, err := readFeed("https://y.com/f", []byte(atom))
	if err != nil || n != "Te-manden" || len(e) != 1 || e[0].title != "Ripe & rå" || e[0].link != "https://www.youtube.com/watch?v=A" || e[0].id != "yt:video:A" {
		t.Fatal(n, e, err)
	}
	n, e, err = readFeed("https://a.dk/rss", []byte(rss))
	if err != nil || n != "Avisen" || len(e) != 2 || e[0].title != "Kød og æg" || e[0].link != "https://a.dk/x" || !strings.Contains(e[0].text, "Kimsufi") || e[1].link != "" {
		t.Fatal(n, e, err)
	}
	for _, bad := range []string{"", "<html><body>hej</body></html>", "{}"} {
		if _, _, err := readFeed("https://a.dk", []byte(bad)); err == nil {
			t.Error(bad)
		}
	}
}

func TestFindAddress(t *testing.T) {
	id := "UCabcdefghijklmnopqrstuv"
	for in, want := range map[string]string{
		"@teamanden":                                    "https://www.youtube.com/@teamanden",
		"https://www.youtube.com/channel/" + id:         ytFeed + id,
		"youtube.com/playlist?list=PL1":                 "https://www.youtube.com/feeds/videos.xml?playlist_id=PL1",
		"https://github.com/heartached/Noctis/releases": "https://github.com/heartached/Noctis/releases.atom",
		"github.com/a/b.c":                              "https://github.com/a/b.c/releases.atom",
		"https://github.com/a/b/":                       "https://github.com/a/b/releases.atom",
		"https://github.com/a/b.git":                    "https://github.com/a/b/releases.atom",
		"https://github.com/a/b/releases/tag/v1?x=1":    "https://github.com/a/b/releases.atom",
		"https://github.com/a/b/commits/main.atom":      "https://github.com/a/b/commits/main.atom",
		"https://github.com/a/b/issues":                 "https://github.com/a/b/issues",
		"version2.dk/rss":                               "https://version2.dk/rss",
	} {
		if got := tidyPage(in); got != want {
			t.Error(in, got)
		}
	}
	if got := findFeed("https://www.youtube.com/@x", `{"externalId":"`+id+`"}`); got != ytFeed+id {
		t.Error(got)
	}
	if got := findFeed("https://a.dk/b/", `<link href="feed.xml" type="application/rss+xml" rel="alternate">`); got != "https://a.dk/b/feed.xml" {
		t.Error(got)
	}
}

func TestWords(t *testing.T) {
	for _, c := range []struct {
		w, s string
		ok   bool
	}{{"", "hvad som helst", true}, {"yerba, mate", "Ny YERBA i dag", true}, {"AI", "send en mail", false}, {"AI", "ny AI-lov", true}, {"kimsufi", "Kimsufis servere", true}, {"te", "teknik", false},
		{"yerba, -reklame", "yerba reklame", false}, {"-sport", "nyt om te", true}, {"-sport", "sportsnyt", false}, {"ø", "en ø", true}} {
		if matches(c.w, c.s) != c.ok {
			t.Errorf("%+v", c)
		}
	}
}

func TestFeedLevels(t *testing.T) {
	g, now := newIgor(t)
	var heard []string
	g.ring = func(s string, _ int) { heard = append(heard, s) }
	list := []entry{{"1", "gammel", "https://a.dk/1", ""}}
	for _, l := range levels {
		heard = nil
		g.s.Notes = nil
		f := &Feed{Level: l}
		g.feedResult(f, "u", "Kanal", list, nil)
		if len(g.s.Notes) != 0 {
			t.Fatal("old things are not news")
		}
		two := append([]entry{{"3", "nyest", "https://a.dk/3", ""}, {"2", "ny", "https://a.dk/2", ""}}, list...)
		g.feedResult(f, "u", "Kanal", two, nil)
		g.feedResult(f, "u", "Kanal", list, nil)
		g.feedResult(f, "u", "Kanal", two, nil)
		want := map[string]string{"vent": "bung", "pling": "pling", "bawk": "bawk", "misc": ""}[l]
		if len(g.s.Notes) != 2 || g.s.Notes[1].Text != "Kanal: nyest" || strings.Join(heard, ",") != want {
			t.Fatal(l, g.s.Notes, heard)
		}
		n, _, ok := g.waiting()
		if ok != (l == "vent") {
			t.Fatal(l, "popup", ok)
		}
		if ok {
			opened := ""
			g.open = func(u string) { opened = u }
			g.act("aabn", map[string]string{"id": fmt.Sprint(n.ID)})
			if opened != "https://a.dk/2" {
				t.Fatal(opened)
			}
		}
	}
	// a flood of quiet news must not push out a reminder
	g.s.Notes = []Note{{ID: 1, Kind: "husk", Text: "te", At: *now}}
	for i := 0; i < 500; i++ {
		g.tell(Note{Kind: "nyt", Level: "misc", Text: "x"}, "")
	}
	if len(g.s.Notes) != 200 || g.s.Notes[0].Text != "te" {
		t.Fatal(len(g.s.Notes), g.s.Notes[0])
	}
}

func TestFeedOverHTTP(t *testing.T) {
	items := "<item><title>en</title><guid>1</guid></item>"
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rss" {
			fmt.Fprintf(w, "<rss><channel><title>Blad</title>%s</channel></rss>", items)
			return
		}
		w.Write([]byte(`<html><link rel="alternate" type="application/rss+xml" href="/rss">`))
	}))
	defer sv.Close()
	g, _ := newIgor(t)
	g.s.Feeds = []Feed{{ID: 1, Page: sv.URL, Level: "misc"}}
	g.checkFeed(1)
	items = "<item><title>to</title><guid>2</guid></item>" + items
	g.checkFeed(1)
	if f := g.s.Feeds[0]; f.Name != "Blad (127.0.0.1)" || f.URL != sv.URL+"/rss" || f.Fails != 0 || len(g.s.Notes) != 1 || g.s.Notes[0].Text != "Blad (127.0.0.1): to" {
		t.Fatal(f, g.s.Notes)
	}
}

func TestSoundsAreSounds(t *testing.T) {
	for _, k := range []string{"bung", "pling", "bawk"} {
		if w := makeSound(k, 100); len(w) < 40000 || string(w[:4]) != "RIFF" {
			t.Error(k, len(w))
		}
	}
}

func TestWordsCanBeChanged(t *testing.T) {
	g, _ := newIgor(t)
	f := &Feed{Words: "bladet", Level: "misc"}
	list := []entry{{"1", "te", "", ""}, {"2", "mate", "", ""}}
	g.feedResult(f, "https://www.avis.dk/rss", "Seneste", list, nil)
	if f.Name != "Seneste (avis.dk)" || f.Hits != 0 || f.Total != 2 {
		t.Fatal(f)
	}
	f.Words = "mate"
	g.feedResult(f, "https://www.avis.dk/rss", "Seneste", list, nil)
	if f.Hits != 1 || len(g.s.Notes) != 0 {
		t.Fatal("new words must not turn old things into news", f, g.s.Notes)
	}
}
