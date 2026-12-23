// Feather Brain: Igor keeps an eye on things. He suggests, he never decides.
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"
)

//go:embed index.html
var page []byte

func openBrowser(u string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		exec.Command("open", u).Start()
	default:
		exec.Command("xdg-open", u).Start()
	}
}

func webURL(s string) error {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return errors.New("Adressen skal starte med http:// eller https://")
	}
	return nil
}

func (g *Igor) act(what string, in map[string]string) (string, error) {
	f := func(k string) string { return strings.TrimSpace(in[k]) }
	var id int
	fmt.Sscan(in["id"], &id)
	g.mu.Lock()
	defer g.mu.Unlock()
	defer g.persist()
	if id == demoID && (what == "set" || what == "igen") {
		g.demo = time.Time{}
		return "", nil
	}
	switch what {
	case "server":
		a := f("addr")
		if strings.Contains(a, "://") {
			if e := webURL(a); e != nil {
				return "", e
			}
		} else if h, p, e := net.SplitHostPort(a); e != nil || h == "" || p == "" {
			return "", errors.New("Skriv en adresse som https://min-server.dk eller min-server.dk:22")
		}
		n := f("name")
		if n == "" {
			n = a
		}
		s := Server{ID: g.id(), Name: n, Addr: a}
		g.s.Servers = append(g.s.Servers, s)
		go g.checkServer(s.ID)
		return "Igor holder øje med " + n + ".", nil
	case "husk":
		t, at, rep, e := parseReminder(f("text"), g.now())
		if e != nil {
			return "", e
		}
		g.s.Reminders = append(g.s.Reminders, Reminder{g.id(), t, at, rep})
		return "", nil
	case "pris":
		if e := webURL(f("url")); e != nil {
			return "", e
		}
		it := Item{ID: g.id(), Name: f("name"), URL: f("url")}
		if t := f("target"); t != "" {
			v, ok := parseNumber(t)
			if !ok {
				return "", errors.New("Grænsen skal være et tal.")
			}
			it.Target = v
		}
		g.s.Items = append(g.s.Items, it)
		go g.checkItem(it.ID)
		return "Igor går hen og kigger på prisen.", nil
	case "nyt":
		p := tidyPage(f("page"))
		if e := webURL(p); e != nil {
			return "", errors.New("Skriv en adresse, eller @navn for en YouTube-kanal. Det her kunne Igor ikke bruge: " + p)
		}
		l := f("level")
		if !slices.Contains(levels, l) {
			l = "misc"
		}
		if len(f("words")) > 500 {
			return "", errors.New("Det er for mange ord.")
		}
		for _, o := range g.s.Feeds {
			if o.Page == p {
				return "", errors.New("Den holder Igor allerede øje med.")
			}
		}
		x := Feed{ID: g.id(), Page: p, Words: f("words"), Level: l}
		g.s.Feeds = append(g.s.Feeds, x)
		go g.checkFeed(x.ID)
		return "Igor går hen og lytter. Han siger til ved det næste nye.", nil
	case "lyd":
		if !slices.Contains(levels, f("level")) {
			return "", errors.New("Det kender Igor ikke.")
		}
		for i := range g.s.Feeds {
			if g.s.Feeds[i].ID == id {
				g.s.Feeds[i].Level = f("level")
				if s := map[string]string{"vent": "bung", "pling": "pling", "bawk": "bawk"}[f("level")]; s != "" && g.ring != nil && g.s.Settings.Sound {
					g.ring(s, g.s.Settings.Volume)
				}
			}
		}
		return "", nil
	case "ord":
		if len(f("words")) > 500 {
			return "", errors.New("Det er for mange ord.")
		}
		for i := range g.s.Feeds {
			if g.s.Feeds[i].ID == id {
				g.s.Feeds[i].Words = f("words")
				go g.checkFeed(id)
			}
		}
		return "Igor læser listen igennem igen.", nil
	case "aabn":
		for i := range g.s.Notes {
			if n := &g.s.Notes[i]; n.ID == id {
				n.Seen = true
				if u := safeLink(n.URL, n.URL); u != "" && g.open != nil {
					g.open(u)
				}
			}
		}
		return "", nil
	case "kig":
		for _, s := range g.s.Feeds {
			if g.now().Sub(s.Checked) > time.Minute {
				go g.checkFeed(s.ID)
			}
		}
		for _, s := range g.s.Servers {
			go g.checkServer(s.ID)
		}
		ids := []int{}
		for _, s := range g.s.Items {
			if g.now().Sub(s.Checked) > 10*time.Minute || s.Fails > 0 && g.now().Sub(s.Checked) > time.Minute {
				ids = append(ids, s.ID)
			}
		}
		go func() {
			for _, i := range ids {
				g.checkItem(i)
			}
		}()
		return "Igor går en runde.", nil
	case "slet":
		n := 0
		g.s.Servers = drop(g.s.Servers, func(x Server) bool { return x.ID == id }, &n)
		g.s.Reminders = drop(g.s.Reminders, func(x Reminder) bool { return x.ID == id }, &n)
		g.s.Feeds = drop(g.s.Feeds, func(x Feed) bool { return x.ID == id }, &n)
		g.s.Items = drop(g.s.Items, func(x Item) bool { return x.ID == id }, &n)
		if n == 0 {
			return "", errors.New("Den var allerede væk.")
		}
		return "Væk.", nil
	case "set":
		for i := range g.s.Notes {
			if id == 0 || g.s.Notes[i].ID == id {
				g.s.Notes[i].Seen = true
			}
		}
		return "", nil
	case "igen":
		for i := range g.s.Notes {
			if n := &g.s.Notes[i]; n.ID == id && n.Kind == "husk" {
				n.Seen = true
				t := strings.TrimPrefix(n.Text, "Mester ville huske: ")
				if j := strings.Index(t, " (den var til "); j >= 0 {
					t = t[:j]
				}
				g.s.Reminders = append(g.s.Reminders, Reminder{g.id(), t, g.now().Add(time.Hour), ""})
				return "Igor prøver igen om en time.", nil
			}
		}
		return "", errors.New("Den kunne Igor ikke finde.")
	case "ops":
		st := Settings{Morning: in["morning"] == "true", Hour: 9, Ntfy: f("ntfy"), Proxy: f("proxy"), Sound: in["sound"] == "true", Popup: in["popup"] == "true", Volume: g.s.Settings.Volume}
		fmt.Sscan(in["hour"], &st.Hour)
		if st.Hour < 0 || st.Hour > 23 {
			return "", errors.New("Timen skal være mellem 0 og 23.")
		}
		if st.Ntfy != "" {
			if e := webURL(st.Ntfy); e != nil {
				return "", e
			}
		}
		if st.Proxy != "" {
			u, e := url.Parse(st.Proxy)
			if e != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "socks5" {
				return "", errors.New("Proxy skrives som socks5://127.0.0.1:3686")
			}
		}
		g.s.Settings = st
		return "Gemt.", nil
	case "popop":
		if !hasPopup {
			return "", errors.New("Popoppen findes kun på Windows.")
		}
		// asked again while it is up: jump ahead, to see him get tired
		waited := time.Duration(0)
		if !g.demo.IsZero() {
			for _, d := range []time.Duration{10 * time.Minute, 17 * time.Minute, 40 * time.Minute, 2 * time.Hour, 50 * time.Hour} {
				if g.now().Sub(g.demo) < d {
					waited = d
					break
				}
			}
		}
		g.demo = g.now().Add(-waited)
		return "Kig nederst til højre. Tryk igen, så går tiden hurtigere.", nil
	case "klonk":
		if in["volume"] != "" {
			v := -1
			fmt.Sscan(in["volume"], &v)
			if v < 0 || v > 100 {
				return "", errors.New("Volumen skal være mellem 0 og 100.")
			}
			g.s.Settings.Volume = v
		}
		if g.ring != nil {
			s := f("sound")
			if s == "" {
				s = "bung"
			}
			g.ring(s, g.s.Settings.Volume)
		}
		return map[string]string{"": "Bung gung.", "pling": "Pling.", "bawk": "Bok bok BAWK."}[f("sound")], nil
	case "prove":
		if g.s.Settings.Ntfy == "" {
			return "", errors.New("Der er ingen telefon at sende til endnu.")
		}
		g.say("brev", "Igor prøver klokken. Ding, Mester.")
		return "Sendt. Kig på telefonen.", nil
	}
	return "", errors.New("Det kender Igor ikke.")
}

func drop[T any](in []T, f func(T) bool, n *int) []T {
	out := []T{}
	for _, x := range in {
		if f(x) {
			*n++
		} else {
			out = append(out, x)
		}
	}
	return out
}

func (g *Igor) handler(host string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		b, e := json.Marshal(struct {
			State
			Version string    `json:"version"`
			Now     time.Time `json:"now"`
		}{g.s, version, g.now()})
		g.mu.Unlock()
		if e != nil {
			http.Error(w, "fejl", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("POST /api/{what}", func(w http.ResponseWriter, r *http.Request) {
		in := map[string]string{}
		if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); e != nil {
			http.Error(w, "forkert format", 400)
			return
		}
		msg, e := g.act(r.PathValue("what"), in)
		out := map[string]string{"ok": msg}
		if e != nil {
			out = map[string]string{"error": e.Error()}
			w.WriteHeader(422)
		}
		json.NewEncoder(w).Encode(out)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only this computer, only our own page. Other sites open in the
		// browser must not be able to read or change anything.
		if r.Host != host || r.Method != "GET" && (r.Header.Get("X-Igor") != "1" || r.Header.Get("Origin") != "http://"+host) {
			http.Error(w, "Nej.", 403)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

func main() {
	port := flag.Int("port", 3690, "port på denne computer")
	quiet := flag.Bool("stille", false, "åbn ikke browseren")
	flag.Parse()
	host := fmt.Sprintf("127.0.0.1:%d", *port)
	ln, e := net.Listen("tcp", host)
	if e != nil {
		fmt.Println("Porten er optaget. Igor kører nok allerede på http://" + host)
		if !*quiet {
			openBrowser("http://" + host)
		}
		time.Sleep(4 * time.Second)
		return
	}
	path := dataPath()
	s, e := load(path)
	if e != nil {
		fmt.Println("Igor kan ikke læse sin huskeseddel:", path, "\n", e)
		fmt.Println("Han rører den ikke. Flyt filen, hvis du vil starte forfra.")
		time.Sleep(20 * time.Second)
		return
	}
	g := &Igor{path: path, s: s, now: time.Now, push: pushNtfy, ring: play, open: openBrowser}
	go func() {
		for {
			g.tick()
			time.Sleep(15 * time.Second)
		}
	}()
	go popup(g)
	fmt.Printf("Feather Brain %s\nIgor er vågen: http://%s\nHuskeseddel: %s\nLuk vinduet, så går Igor i seng.\n", version, host, path)
	if !*quiet {
		openBrowser("http://" + host)
	}
	srv := &http.Server{Handler: g.handler(host), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.Serve(ln))
}
