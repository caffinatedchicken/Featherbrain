package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// parseReminder reads short Danish notes such as "tandlæge torsdag 10",
// "læse i dag", "hver dag kl 8 tage medicin" or "te om 20 min".
// No AI: the same words always give the same time.
var days = map[string]time.Weekday{"mandag": 1, "tirsdag": 2, "onsdag": 3, "torsdag": 4, "fredag": 5, "lørdag": 6, "søndag": 0}

const clock = `(?:\s+(?:kl\.?\s*)?(\d{1,2})(?:[:.](\d{2}))?)?`
const start = `(?i)(?:^|\s)`
const end = `(?:$|[\s,.!])`

var (
	reIn    = regexp.MustCompile(start + `om\s+(\d{1,3}|en|et)\s+(minut|minutter|min|time|timer|t|dag|dage|uge|uger)` + end)
	reDate  = regexp.MustCompile(start + `(?:d\.?\s*|den\s+)?(\d{1,2})[/](\d{1,2})(?:[/](\d{4}))?` + clock + end)
	reEvery = regexp.MustCompile(start + `hver\s+(dag|mandag|tirsdag|onsdag|torsdag|fredag|lørdag|søndag)` + clock + end)
	reDay   = regexp.MustCompile(start + `(i\s*dag|i\s*aften|i\s*morgen|i\s*overmorgen|(?:på\s+)?(?:mandag|tirsdag|onsdag|torsdag|fredag|lørdag|søndag))` + clock + end)
	reClock = regexp.MustCompile(start + `kl\.?\s*(\d{1,2})(?:[:.](\d{2}))?` + end)
)

func parseReminder(in string, now time.Time) (text string, at time.Time, repeat string, err error) {
	s := strings.TrimSpace(in)
	if s == "" {
		return "", at, "", errors.New("Der står ikke noget at huske.")
	}
	if len([]rune(s)) > 300 {
		return "", at, "", errors.New("Den er for lang. Højst 300 tegn.")
	}
	cut := func(loc []int) {
		s = strings.Join(strings.Fields(s[:loc[0]]+" "+s[loc[1]:]), " ")
	}
	grp := func(src string, loc []int, i int) string {
		if loc[2*i] < 0 {
			return ""
		}
		return strings.ToLower(src[loc[2*i]:loc[2*i+1]])
	}
	h, m, hasClock := 0, 0, false
	setClock := func(hs, ms string) error {
		if hs == "" {
			return nil
		}
		h, _ = strconv.Atoi(hs)
		m = 0
		if ms != "" {
			m, _ = strconv.Atoi(ms)
		}
		if h > 23 || m > 59 {
			return errors.New("Det klokkeslæt findes ikke.")
		}
		hasClock = true
		return nil
	}
	// a clock standing on its own ("kl 8 ring til X i morgen")
	lateClock := func() error {
		if hasClock {
			return nil
		}
		src := s
		if l := reClock.FindStringSubmatchIndex(src); l != nil {
			if e := setClock(grp(src, l, 1), grp(src, l, 2)); e != nil {
				return e
			}
			cut(l)
		}
		return nil
	}
	on := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, now.Location())
	}
	src := s
	switch {
	case reIn.MatchString(src):
		l := reIn.FindStringSubmatchIndex(src)
		n, e := strconv.Atoi(grp(src, l, 1))
		if e != nil {
			n = 1
		}
		switch u := grp(src, l, 2); {
		case strings.HasPrefix(u, "min"):
			at = now.Add(time.Duration(n) * time.Minute)
		case strings.HasPrefix(u, "t"):
			at = now.Add(time.Duration(n) * time.Hour)
		case strings.HasPrefix(u, "dag"):
			at = now.AddDate(0, 0, n)
		default:
			at = now.AddDate(0, 0, 7*n)
		}
		cut(l)
	case reEvery.MatchString(src):
		l := reEvery.FindStringSubmatchIndex(src)
		what := grp(src, l, 1)
		if err = setClock(grp(src, l, 2), grp(src, l, 3)); err != nil {
			return
		}
		cut(l)
		if err = lateClock(); err != nil {
			return
		}
		if !hasClock {
			h = 10
		}
		if what == "dag" {
			repeat = "dag"
			at = on(now)
			if !at.After(now) {
				at = on(now.AddDate(0, 0, 1))
			}
		} else {
			repeat = "uge"
			d := (int(days[what]) - int(now.Weekday()) + 7) % 7
			at = on(now.AddDate(0, 0, d))
			if !at.After(now) {
				at = on(now.AddDate(0, 0, d+7))
			}
		}
	case reDate.MatchString(src):
		l := reDate.FindStringSubmatchIndex(src)
		d, _ := strconv.Atoi(grp(src, l, 1))
		mo, _ := strconv.Atoi(grp(src, l, 2))
		y := now.Year()
		ys := grp(src, l, 3)
		if ys != "" {
			y, _ = strconv.Atoi(ys)
		}
		if err = setClock(grp(src, l, 4), grp(src, l, 5)); err != nil {
			return
		}
		cut(l)
		if err = lateClock(); err != nil {
			return
		}
		if !hasClock {
			h = 10
		}
		valid := func(y int) bool {
			t := time.Date(y, time.Month(mo), d, 12, 0, 0, 0, now.Location())
			return mo >= 1 && mo <= 12 && t.Day() == d && int(t.Month()) == mo
		}
		at = time.Date(y, time.Month(mo), d, h, m, 0, 0, now.Location())
		if ys == "" && at.Before(now) {
			y++
			at = time.Date(y, time.Month(mo), d, h, m, 0, 0, now.Location())
		}
		if !valid(y) {
			err = errors.New("Den dato findes ikke.")
			return
		}
	case reDay.MatchString(src):
		l := reDay.FindStringSubmatchIndex(src)
		w := strings.Join(strings.Fields(strings.TrimPrefix(grp(src, l, 1), "på ")), "")
		if err = setClock(grp(src, l, 2), grp(src, l, 3)); err != nil {
			return
		}
		cut(l)
		if err = lateClock(); err != nil {
			return
		}
		switch w {
		case "idag", "iaften":
			if !hasClock {
				h = 18
				if w == "iaften" {
					h = 20
				}
				at = on(now)
				if !at.After(now) {
					at = now.Add(time.Hour)
				}
			} else {
				at = on(now)
			}
		case "imorgen", "iovermorgen":
			if !hasClock {
				h = 10
			}
			n := 1
			if w == "iovermorgen" {
				n = 2
			}
			at = on(now.AddDate(0, 0, n))
		default:
			if !hasClock {
				h = 10
			}
			d := (int(days[w]) - int(now.Weekday()) + 7) % 7
			at = on(now.AddDate(0, 0, d))
			if !at.After(now) {
				at = on(now.AddDate(0, 0, d+7))
			}
		}
	case reClock.MatchString(src):
		if err = lateClock(); err != nil {
			return
		}
		at = on(now)
		if !at.After(now) {
			at = on(now.AddDate(0, 0, 1))
		}
	default:
		err = errors.New(`Igor kan ikke se hvornår. Prøv "i morgen kl 10", "torsdag 14", "om 20 min" eller "24/12 kl 9".`)
		return
	}
	if !at.After(now) {
		err = errors.New("Det tidspunkt er allerede gået.")
		return
	}
	text = strings.Trim(s, " ,.-")
	if text == "" {
		err = errors.New("Igor kan se hvornår, men ikke hvad.")
	}
	return
}
