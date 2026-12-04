package web

import (
	"net/url"
	"strconv"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/layout"
)

// ogImage is the link preview of every page: the Bingo preview of
// keyforge-ui, at its versioned URL.
var ogImage = bingoApp.OG()

// bingoApp is the Bingo app of the keyforge-ui registry.
var bingoApp, _ = kfui.AppByID(kfui.Bingo)

// boardFrame returns the part of the page shell that a board page gives:
// the title, the description, the canonical path, the link preview, the week
// navigation and the Print action.
func boardFrame(v BoardView, nav WeekNav, path string) layout.Page {
	p := layout.Page{
		FullTitle:   "KeyForge Bingo",
		Description: Description,
		Path:        path,
		OG:          ogImage,
		Middle:      layout.DateNavBar(nav.DateNav()),
		Actions:     []layout.Action{printAction()},
		Feedback:    templ.Attributes{"data-board": v.ID},
	}

	// A week page points at the preview of its board.
	if nav.Week > 0 {
		p.OG = weekOG(nav.Week)
	}

	switch {
	case nav.Week == 0:
		p.FullTitle = v.Title + " · KeyForge Bingo"
		p.Description = "A random KeyForge bingo board: " + v.Title +
			". Play it and track it on your phone."
	case path != "/":
		week := "Week " + strconv.Itoa(nav.Week)
		p.FullTitle = week + " (" + nav.Dates() + ") · KeyForge Bingo"
		p.Description = "The KeyForge bingo board of week " + strconv.Itoa(nav.Week) +
			", " + nav.Dates() + ": " + v.Title +
			". Play it and track it on your phone, or print it."
	}

	p.OG.Title = p.FullTitle

	return p
}

// printFrame returns the part of the page shell that the print page gives.
// The count and the layout pick the page content, so the canonical path
// keeps them.
func printFrame(count int, layoutName string) layout.Page {
	q := url.Values{"count": {strconv.Itoa(count)}, "layout": {layoutName}}

	return layout.Page{
		Title:       "Print boards",
		Description: "Printable KeyForge bingo boards, each with a QR code to track it on a phone.",
		Path:        "/print?" + q.Encode(),
		OG:          ogImage,
		Body: templ.Attributes{
			"class":        "print-page " + layoutName,
			"data-signals": "{count: " + strconv.Itoa(count) + ", layout: " + js(layoutName) + "}",
		},
	}
}

// printAction opens the print dialog.
func printAction() layout.Action {
	return layout.Action{
		ID:     "print-open",
		ItemID: "print-item",
		Label:  "Print boards",
		Icon:   printIcon(),
		Attrs:  templ.Attributes{"data-mk-open": "print"},
	}
}

// weekOG is the link preview of week n: its board one spot away from a
// bingo (/og/w/<n>.jpg), with the size and the type of the site preview.
func weekOG(n int) layout.OG {
	o := ogImage
	o.Image = Origin + "/og/w/" + strconv.Itoa(n) + ".jpg"
	o.ImageAlt = "The KeyForge bingo board of week " + strconv.Itoa(n) +
		", with key tokens one spot away from a bingo"

	return o
}
