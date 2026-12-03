package web

import "net/url"

// Origin is the scheme and host of the production site. A canonical link
// always uses it, so a Cloud Run host never shows in a canonical link.
const Origin = "https://bingo.keyforge.cards"

// Canonical returns the canonical URL of a page: Origin, the routed path and
// the query parameters that pick the page content. The caller gives only
// those parameters, so a tracking parameter such as utm_source never shows.
// url.Values.Encode sorts the parameters by name.
func Canonical(path string, keep url.Values) string {
	if len(keep) == 0 {
		return Origin + path
	}

	return Origin + path + "?" + keep.Encode()
}
