package main

import (
	"encoding/json"
	"errors"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	reLD    = regexp.MustCompile(`(?is)<script[^>]*type\s*=\s*["']?application/ld\+json["']?[^>]*>(.*?)</script>`)
	reTag   = regexp.MustCompile(`(?is)<[a-z][^>]*(?:itemprop|property|name)\s*=\s*["'](?:price|pricecurrency|product:price:amount|og:price:amount|product:price:currency|og:price:currency)["'][^>]*>`)
	reAttr  = regexp.MustCompile(`(?is)([a-z:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	reTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// parseNumber reads 1.234,50 and 1,234.50 and 39,95 and 39.95.
func parseNumber(s string) (float64, bool) {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' || r == ',' || r == '.' {
			b.WriteRune(r)
		}
	}
	t := strings.Trim(b.String(), ".,")
	c, d := strings.LastIndex(t, ","), strings.LastIndex(t, ".")
	switch {
	case c >= 0 && d >= 0:
		if c > d {
			t = strings.ReplaceAll(strings.ReplaceAll(t, ".", ""), ",", ".")
		} else {
			t = strings.ReplaceAll(t, ",", "")
		}
	case c >= 0:
		if strings.Count(t, ",") > 1 || len(t)-c-1 == 3 {
			t = strings.ReplaceAll(t, ",", "")
		} else {
			t = strings.Replace(t, ",", ".", 1)
		}
	case strings.Count(t, ".") > 1:
		t = strings.ReplaceAll(t, ".", "")
	}
	f, e := strconv.ParseFloat(t, 64)
	return f, e == nil && f > 0 && !math.IsInf(f, 0)
}

type offer struct {
	Name, Currency string
	Price          float64
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, x > 0
	case string:
		return parseNumber(x)
	}
	return 0, false
}

func isType(m map[string]any, want string) bool {
	switch t := m["@type"].(type) {
	case string:
		return strings.HasSuffix(t, want)
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok && strings.HasSuffix(s, want) {
				return true
			}
		}
	}
	return false
}

// readOffer finds the lowest price among a product's offers.
func readOffer(v any, o *offer) bool {
	found := false
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			found = readOffer(e, o) || found
		}
	case map[string]any:
		cur, _ := x["priceCurrency"].(string)
		p, ok := num(x["price"])
		if !ok {
			p, ok = num(x["lowPrice"])
		}
		if !ok && x["priceSpecification"] != nil {
			return readOffer(x["priceSpecification"], o)
		}
		if !ok {
			return x["offers"] != nil && readOffer(x["offers"], o)
		}
		if o.Price == 0 || p < o.Price {
			o.Price = p
			o.Currency = cur
		}
		found = true
	}
	return found
}

// findProduct walks the page's own product data. The first product is the
// page's; "related products" come later and must not win.
func findProduct(v any, depth int) (offer, bool) {
	if depth > 8 {
		return offer{}, false
	}
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if o, ok := findProduct(e, depth+1); ok {
				return o, true
			}
		}
	case map[string]any:
		if isType(x, "Product") || isType(x, "ProductGroup") {
			var o offer
			src := x["offers"]
			if src == nil {
				src = x["hasVariant"]
			}
			if readOffer(src, &o) {
				o.Name, _ = x["name"].(string)
				return o, true
			}
		}
		for _, k := range []string{"@graph", "mainEntity"} {
			if o, ok := findProduct(x[k], depth+1); ok {
				return o, true
			}
		}
	}
	return offer{}, false
}

var errNoPrice = errors.New("Butikken skriver ikke prisen på en måde, Igor kan læse.")

func readPrice(page string) (offer, error) {
	title := ""
	if m := reTitle.FindStringSubmatch(page); m != nil {
		title = strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
	}
	done := func(o offer) (offer, error) {
		if o.Name == "" {
			o.Name = title
		}
		o.Name = html.UnescapeString(o.Name)
		if r := []rune(o.Name); len(r) > 120 {
			o.Name = string(r[:120])
		}
		o.Currency = strings.ToUpper(strings.TrimSpace(o.Currency))
		if len(o.Currency) > 4 {
			o.Currency = o.Currency[:3]
		}
		return o, nil
	}
	for _, m := range reLD.FindAllStringSubmatch(page, 30) {
		var v any
		if json.Unmarshal([]byte(strings.TrimSpace(m[1])), &v) == nil {
			if o, ok := findProduct(v, 0); ok {
				return done(o)
			}
		}
	}
	var o offer
	for _, t := range reTag.FindAllString(page, 40) {
		a := map[string]string{}
		for _, m := range reAttr.FindAllStringSubmatch(t, -1) {
			a[strings.ToLower(m[1])] = html.UnescapeString(m[2] + m[3])
		}
		key := strings.ToLower(a["itemprop"] + a["property"] + a["name"])
		if strings.Contains(key, "currency") {
			if o.Currency == "" {
				o.Currency = a["content"]
			}
		} else if o.Price == 0 {
			if p, ok := parseNumber(a["content"]); ok {
				o.Price = p
			}
		}
	}
	if o.Price > 0 {
		return done(o)
	}
	return offer{Name: title}, errNoPrice
}
