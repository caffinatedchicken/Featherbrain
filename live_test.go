package main

import (
	"os"
	"strings"
	"testing"
)

// Only runs when asked: it needs the real net.
func TestLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip()
	}
	for _, u := range strings.Fields(os.Getenv("LIVE")) {
		at, name, list, err := fetchFeed("", u, "")
		t.Logf("LIVE %s | %s | %s | %d | %v", u, at, name, len(list), err)
		if len(list) > 0 {
			t.Logf("LIVE    newest: %s %s", list[0].title, list[0].link)
		}
		if final, b, e := download("", u); e == nil {
			t.Logf("LIVE    page %s, %d bytes, %d link tags, feed found: %q", final, len(b), len(reLinkTag.FindAllString(string(b), -1)), findFeed(final, string(b)))
			for _, l := range reLinkTag.FindAllString(string(b), -1) {
				if strings.Contains(l, "atom") {
					t.Log("LIVE    ", l)
				}
			}
		} else {
			t.Log("LIVE    page:", e)
		}
	}
}
