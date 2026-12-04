// Package web renders the pages and serves the embedded static files.
package web

import (
	"embed"
	"io/fs"
	"net/http"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/assets"
	"github.com/dmikalova/mklv-ui/layout"
)

//go:embed static
var embedded embed.FS

// Static is the static file tree: CSS, JS, fonts and images.
var Static = func() fs.FS {
	sub, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err) // The embed directive guarantees the directory.
	}

	return sub
}()

// Origin is the scheme and host of the production site. The canonical links,
// the link preview image and the QR codes use it, never the Host of a
// request, so a Cloud Run host never shows in a page.
const Origin = "https://bingo.keyforge.cards"

// Description is the description of the home page.
const Description = "Play this week's KeyForge bingo board, track it on your phone, or print it."

// storage are the localStorage keys of bingo.js. The About dialog lists them.
var storage = []layout.Entry{
	{Name: "bingo:<board id>", Purpose: "the spots that you marked on that board"},
}

// Site is the frame of every page: the header, the dialogs, the themes and
// the static files. kfui.Themes builds the themes. Its test fails on a theme
// below the contrast minimums, so a bad theme cannot get here.
var Site = func() *layout.Site {
	s, err := kfui.NewSite(kfui.Site{
		App:         kfui.Bingo,
		Static:      Static,
		Title:       "KeyForge Bingo",
		Description: Description,
		Intro:       aboutText(),
		Credits: []layout.Credit{
			{
				Text: "The token, house and logo images come from keyforge-data",
				URL:  "https://github.com/dmikalova/keyforge-data",
			},
			kfui.CreditDatastar,
		},
		Storage: storage,
		Server: []string{
			"The boards: each week's board and each random board, with no data about you.",
			"Each feedback message, with the board that you were on.",
		},
		TZ:       true,
		Feedback: true,
		Help:     layout.Help{Title: "How to play", Content: helpText()},
		Random:   true,
		Shortcuts: []layout.Shortcut{
			{Keys: "← →", Text: "Go to the previous or the next week"},
		},
		Fonts:  []layout.Font{{Name: "font/TeutonFett-Regular.woff", Type: "font/woff"}},
		Styles: []string{"css/app.css"},
		// bingo.js sets the status hook of the calendar, so it comes first.
		Scripts:  []string{"js/bingo.js", assets.Calendar},
		Datastar: true,
	})
	if err != nil {
		panic(err)
	}

	return s
}()

// Asset returns the versioned URL of a static file.
func Asset(name string) string { return Site.Files.Asset(name) }

// HasAsset reports whether static file name exists.
func HasAsset(name string) bool { return Site.Files.HasAsset(name) }

// StaticHandler serves the static files under /static/, with the mklv-ui
// assets and the themes.
func StaticHandler() http.Handler { return Site.Files.Handler() }

// FaviconHandler serves the favicon of the default theme at /favicon.svg.
func FaviconHandler() http.Handler { return Site.Files.File(Site.Theme.DefaultFavicon()) }

// OGHandler serves the link preview image of keyforge-ui at the old URL
// /og.jpg.
func OGHandler() http.Handler { return Site.Files.File(bingoApp.PreviewFile()) }

// NotFoundHandler serves the 404 page in the page shell.
func NotFoundHandler() http.Handler { return layout.NotFoundHandler(Site) }
