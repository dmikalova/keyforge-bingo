package web

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// qrQuietZone is the blank border, in modules, that scanners need.
const qrQuietZone = 2

// qrSVG draws text as a QR code in SVG. Each dark module is one unit square
// in a single path, so the image scales to any size.
func qrSVG(text string) string {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		// Only text too long for a QR code fails, and board URLs are short.
		return ""
	}

	n := code.Size + 2*qrQuietZone

	var path strings.Builder

	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x+qrQuietZone, y+qrQuietZone)
			}
		}
	}

	return fmt.Sprintf(
		`<svg class="qr" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="QR code for %s" shape-rendering="crispEdges">`+
			`<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="%s"/></svg>`,
		n,
		n,
		escapeAttr(text),
		n,
		n,
		path.String(),
	)
}

func escapeAttr(s string) string {
	return strings.NewReplacer(`&`, "&amp;", `"`, "&quot;", `<`, "&lt;", `>`, "&gt;").Replace(s)
}
