package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Igor struct {
	mu   sync.Mutex
	path string
	s    State
	now  func() time.Time
	busy sync.Map
	push func(topic, proxy, text string) error
	ring func(sound string, vol int)
	open func(u string)
	demo time.Time // a trial popup, not a real reminder
}

func (g *Igor) id() int { g.s.Next++; return g.s.Next }

// persist must be called with the lock held.
func (g *Igor) persist() {
	if e := save(g.path, &g.s); e != nil {
		log.Println("Igor kunne ikke gemme:", e)
	}
}

// say must be called with the lock held.
func (g *Igor) say(kind, text string) { g.tell(Note{Kind: kind, Text: text}, "bung") }

// waits: the note stays on top, and in the popup, until it is answered.
func (n Note) waits() bool {
	return !n.Seen && (n.Kind == "husk" || n.Kind == "nyt" && n.Level == "vent")
}

// tell writes a note. Without a sound it is quiet, on the phone too.
func (g *Igor) tell(n Note, sound string) {
	n.ID, n.At = g.id(), g.now()
	g.s.Notes = append(g.s.Notes, n)
	for i := 0; len(g.s.Notes) > 200 && i < len(g.s.Notes); { // the oldest go, but never one that waits
		if g.s.Notes[i].waits() {
			i++
			continue
		}
		g.s.Notes = append(g.s.Notes[:i], g.s.Notes[i+1:]...)
	}
	if sound != "" {
		g.call(n.Text, sound)
	}
}

// call makes the sound and tells the phone, if they are turned on.
func (g *Igor) call(text, sound string) {
	if g.s.Settings.Sound && g.ring != nil {
		g.ring(sound, g.s.Settings.Volume)
	}
	if t := g.s.Settings.Ntfy; t != "" && g.push != nil {
		p := g.s.Settings.Proxy
		go func() {
			if e := g.push(t, p, text); e != nil {
				log.Println("Kunne ikke sende til telefonen:", e)
			}
		}()
	}
}

func client(proxy string) (*http.Client, error) {
	t := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		DisableKeepAlives:     true,
	}
	if proxy != "" {
		u, e := url.Parse(proxy)
		if e != nil {
			return nil, e
		}
		t.Proxy = http.ProxyURL(u) // no fallback: a dead proxy means no traffic
	}
	return &http.Client{Transport: t, Timeout: 30 * time.Second}, nil
}

func get(ctx context.Context, proxy, u string) (*http.Response, error) {
	c, e := client(proxy)
	if e != nil {
		return nil, e
	}
	r, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "Mozilla/5.0 (compatible; FeatherBrain/"+version+")")
	r.Header.Set("Accept", "text/html,*/*;q=0.8")
	r.Header.Set("Accept-Language", "en,da;q=0.8")
	return c.Do(r)
}

func pushNtfy(topic, proxy, text string) error {
	c, e := client(proxy)
	if e != nil {
		return e
	}
	r, e := c.Post(topic, "text/plain; charset=utf-8", strings.NewReader(text))
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode >= 300 {
		return fmt.Errorf("svar %d", r.StatusCode)
	}
	return nil
}

func plain(e error) string {
	var d *net.DNSError
	switch m := e.Error(); {
	case errors.As(e, &d):
		return "adressen findes ikke"
	case strings.Contains(m, "refused"):
		return "forbindelsen blev afvist"
	case strings.Contains(m, "certificate"), strings.Contains(m, "x509"):
		return "certifikatet er ikke i orden"
	case strings.Contains(strings.ToLower(m), "timeout"), strings.Contains(m, "deadline"):
		return "ingen svar i tide"
	}
	return "kunne ikke få forbindelse"
}

// probe returns a short detail, the certificate's end date and an error.
func probe(proxy, addr string) (string, time.Time, error) {
	t0 := time.Now()
	if !strings.Contains(addr, "://") {
		c, e := net.DialTimeout("tcp", addr, 10*time.Second)
		if e != nil {
			return "", time.Time{}, errors.New(plain(e))
		}
		c.Close()
		return fmt.Sprintf("svarer på %d ms", time.Since(t0).Milliseconds()), time.Time{}, nil
	}
	r, e := get(context.Background(), proxy, addr)
	if e != nil {
		return "", time.Time{}, errors.New(plain(e))
	}
	defer r.Body.Close()
	var exp time.Time
	if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		exp = r.TLS.PeerCertificates[0].NotAfter
	}
	if r.StatusCode >= 500 {
		return "", exp, fmt.Errorf("serveren svarer med fejl %d", r.StatusCode)
	}
	return fmt.Sprintf("svarer på %d ms", time.Since(t0).Milliseconds()), exp, nil
}

func (g *Igor) checkServer(id int) {
	key := fmt.Sprint("s", id)
	if _, on := g.busy.LoadOrStore(key, 1); on {
		return
	}
	defer g.busy.Delete(key)
	g.mu.Lock()
	var addr string
	for _, s := range g.s.Servers {
		if s.ID == id {
			addr = s.Addr
		}
	}
	proxy := g.s.Settings.Proxy
	g.mu.Unlock()
	if addr == "" {
		return
	}
	detail, exp, err := probe(proxy, addr)
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := range g.s.Servers {
		if s := &g.s.Servers[i]; s.ID == id {
			g.serverResult(s, detail, exp, err)
			g.persist()
		}
	}
}

// serverResult: one failed look is never an alarm. Two in a row is.
func (g *Igor) serverResult(s *Server, detail string, exp time.Time, err error) {
	now := g.now()
	s.Checked = now
	if !exp.IsZero() {
		s.Expires = exp
	}
	if err != nil {
		s.Fails++
		s.Detail = err.Error()
		if s.Fails >= 2 && s.State != "nede" {
			s.State, s.Since = "nede", now
			g.say("server", fmt.Sprintf("Mester. %s svarer ikke: %s. Igor har prøvet to gange.", s.Name, s.Detail))
		}
		return
	}
	s.Fails, s.Detail = 0, detail
	if s.State == "nede" {
		g.say("server", fmt.Sprintf("%s er oppe igen, Mester. Den var væk i %s.", s.Name, span(now.Sub(s.Since))))
	}
	if s.State != "oppe" {
		s.State, s.Since = "oppe", now
	}
	if !s.Expires.IsZero() && s.Expires.Sub(now) < 14*24*time.Hour && !s.CertWarn.Equal(s.Expires) {
		s.CertWarn = s.Expires
		g.say("server", fmt.Sprintf("Certifikatet på %s udløber %s, Mester.", s.Name, s.Expires.Local().Format("2/1")))
	}
}

func span(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return "et øjeblik"
	case d < 2*time.Hour:
		return fmt.Sprintf("%d minutter", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d timer", int(d.Hours()))
	}
	return fmt.Sprintf("%d dage", int(d.Hours()/24))
}

func fetchOffer(proxy, u string) (offer, error) {
	r, e := get(context.Background(), proxy, u)
	if e != nil {
		return offer{}, errors.New("Butikken: " + plain(e))
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return offer{}, fmt.Errorf("Butikken svarede med %d.", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if e != nil {
		return offer{}, errors.New("Butikken: " + plain(e))
	}
	return readPrice(string(b))
}

func (g *Igor) checkItem(id int) {
	key := fmt.Sprint("p", id)
	if _, on := g.busy.LoadOrStore(key, 1); on {
		return
	}
	defer g.busy.Delete(key)
	g.mu.Lock()
	var u string
	for _, s := range g.s.Items {
		if s.ID == id {
			u = s.URL
		}
	}
	proxy := g.s.Settings.Proxy
	g.mu.Unlock()
	if u == "" {
		return
	}
	o, err := fetchOffer(proxy, u)
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := range g.s.Items {
		if s := &g.s.Items[i]; s.ID == id {
			g.priceResult(s, o, err)
			g.persist()
		}
	}
}

func money(p float64, cur string) string {
	return strings.TrimSpace(strings.Replace(fmt.Sprintf("%.2f", p), ".", ",", 1) + " " + cur)
}

func (g *Igor) priceResult(it *Item, o offer, err error) {
	now := g.now()
	it.Checked = now
	if it.Name == "" {
		it.Name = o.Name
	}
	if err != nil {
		it.Fails++
		it.Detail = err.Error()
		if it.Fails == 3 {
			n := it.Name
			if n == "" {
				n = it.URL
			}
			g.say("pris", fmt.Sprintf("Igor kan ikke længere læse prisen på %s. %s", n, it.Detail))
		}
		return
	}
	it.Fails, it.Detail = 0, ""
	if o.Currency != it.Currency && len(it.History) > 0 && o.Currency != "" && it.Currency != "" {
		it.Detail = "Butikken viste " + o.Currency + " i stedet for " + it.Currency + ". Den pris tæller ikke med."
		return
	}
	if o.Currency != "" {
		it.Currency = o.Currency
	}
	low, first, prev := 0.0, now, 0.0
	for i, p := range it.History {
		if i == 0 {
			first = p.At
		}
		if low == 0 || p.Price < low {
			low = p.Price
		}
		prev = p.Price
	}
	// store changes, plus at most one unchanged point a day
	if n := len(it.History); n == 0 || prev != o.Price || now.Sub(it.History[n-1].At) >= 24*time.Hour {
		it.History = append(it.History, Point{now, o.Price})
		if len(it.History) > 1000 {
			it.History = it.History[len(it.History)-1000:]
		}
	}
	if o.Price > prev && prev > 0 {
		it.Told = 0 // it went up: the next drop is news again
	}
	watched := now.Sub(first)
	record := low > 0 && o.Price < low && watched >= 7*24*time.Hour
	hit := it.Target > 0 && o.Price <= it.Target
	if (hit || record) && (it.Told == 0 || o.Price < it.Told) {
		it.Told = o.Price
		msg := fmt.Sprintf("Mester. %s koster %s.", it.Name, money(o.Price, it.Currency))
		if hit {
			msg += " Det er under din grænse på " + money(it.Target, it.Currency) + "."
		}
		if record {
			msg += fmt.Sprintf(" Det er det billigste, Igor har set i %s.", span(watched))
		}
		g.say("pris", msg+" Husk fragt og told.")
	}
}

func (g *Igor) reminders() {
	now := g.now()
	changed := false
	keep := g.s.Reminders[:0:0]
	for _, r := range g.s.Reminders {
		if r.At.After(now) {
			keep = append(keep, r)
			continue
		}
		changed = true
		t := "Mester ville huske: " + r.Text
		if late := now.Sub(r.At); late > 10*time.Minute {
			t += fmt.Sprintf(" (den var til %s. Igor sov.)", r.At.Local().Format("2/1 kl. 15:04"))
		}
		g.say("husk", t)
		if r.Repeat != "" {
			step := 1
			if r.Repeat == "uge" {
				step = 7
			}
			for !r.At.After(now) {
				r.At = r.At.Local().AddDate(0, 0, step)
			}
			keep = append(keep, r)
		}
	}
	if changed {
		g.s.Reminders = keep
		g.persist()
	}
}

// nudge: a reminder nobody has seen after ten minutes gets one more knock.
func (g *Igor) nudge() {
	now := g.now()
	var texts []string
	for i := range g.s.Notes {
		n := &g.s.Notes[i]
		if !n.waits() || n.Nudged || now.Sub(n.At) < 10*time.Minute {
			continue
		}
		n.Nudged = true
		if now.Sub(n.At) < 2*time.Hour { // older than that: Igor slept, let it lie
			texts = append(texts, strings.TrimPrefix(n.Text, "Mester ville huske: "))
		}
	}
	if len(texts) > 0 {
		g.call("Bare et lille prik, Mester: "+strings.Join(texts, " · "), "bung")
		g.persist()
	}
}

const demoID = -1

// waiting gives the oldest reminder nobody has answered, and how many more there are.
func (g *Igor) waiting() (n Note, more int, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.demo.IsZero() {
		return Note{ID: demoID, At: g.demo, Text: "Bare en prøve, Mester"}, 0, true
	}
	if !g.s.Settings.Popup {
		return
	}
	for _, x := range g.s.Notes {
		if !x.waits() {
			continue
		}
		if ok {
			more++
			continue
		}
		n, ok = x, true
		n.Text = strings.TrimPrefix(n.Text, "Mester ville huske: ")
	}
	return
}

// tplus writes how long something has waited, like a rocket launch.
func tplus(d time.Duration) string {
	s := max(int(d.Seconds()), 0)
	if s >= 86400 {
		return fmt.Sprintf("T+ %dd %02d:%02d:%02d", s/86400, s/3600%24, s/60%60, s%60)
	}
	if s >= 3600 {
		return fmt.Sprintf("T+ %d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("T+ %02d:%02d", s/60, s%60)
}

func (g *Igor) brief() {
	now := g.now()
	day := now.Format("2006-01-02")
	if !g.s.Settings.Morning || now.Hour() < g.s.Settings.Hour || g.s.LastBrief == day {
		return
	}
	g.s.LastBrief = day
	defer g.persist()
	if len(g.s.Servers)+len(g.s.Reminders)+len(g.s.Items)+len(g.s.Feeds) == 0 {
		return
	}
	var out []string
	var down []string
	for _, s := range g.s.Servers {
		if s.State == "nede" {
			down = append(down, s.Name)
		}
	}
	if len(down) > 0 {
		out = append(out, "Nede: "+strings.Join(down, ", ")+".")
	} else if len(g.s.Servers) > 0 {
		out = append(out, "Ingen servere er meldt nede.")
	}
	var today []string
	for _, r := range g.s.Reminders {
		if r.At.Local().Format("2006-01-02") == day {
			today = append(today, r.At.Local().Format("15:04")+" "+r.Text)
		}
	}
	if len(today) > 0 {
		out = append(out, "I dag: "+strings.Join(today, " · ")+".")
	} else {
		out = append(out, "Ingen aftaler i dag.")
	}
	news := 0
	for _, n := range g.s.Notes {
		if n.Kind == "nyt" && !n.Seen {
			news++
		}
	}
	if news == 1 {
		out = append(out, "1 nyhed ligger og venter.")
	} else if news > 1 {
		out = append(out, fmt.Sprintf("%d nyheder ligger og venter.", news))
	}
	g.say("brev", "Morgenbrev, Mester. "+strings.Join(out, " "))
}

func (g *Igor) tick() {
	g.mu.Lock()
	g.nudge()
	g.reminders()
	g.brief()
	now := g.now()
	var srv, itm, fed []int
	for _, s := range g.s.Servers {
		wait := 5 * time.Minute
		if s.Fails == 1 {
			wait = time.Minute
		}
		if now.Sub(s.Checked) >= wait {
			srv = append(srv, s.ID)
		}
	}
	for _, s := range g.s.Items {
		if now.Sub(s.Checked) >= 12*time.Hour {
			itm = append(itm, s.ID)
		}
	}
	for _, f := range g.s.Feeds {
		wait := time.Hour
		if f.Level == "vent" {
			wait = 10 * time.Minute
		}
		if now.Sub(f.Checked) >= wait {
			fed = append(fed, f.ID)
		}
	}
	g.mu.Unlock()
	go func() {
		for _, id := range fed {
			g.checkFeed(id)
		}
	}()
	for _, id := range srv {
		go g.checkServer(id)
	}
	go func() {
		for _, id := range itm { // one shop at a time
			g.checkItem(id)
		}
	}()
}
