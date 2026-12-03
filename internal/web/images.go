package web

import (
	"strings"

	"github.com/dmikalova/keyforge-bingo/internal/board"
)

// assetBase is where keyforge-data publishes the shared KeyForge images: the
// icons at icons/<group>/<name>.webp and the art at art/<group>/<name>.webp
// (keyforge-data ADR 0010). The site keeps no copy of them.
const assetBase = "https://storage.googleapis.com/mklv-keyforge-cards-public/images/"

// sharedBackgrounds maps a spot background name (spots.Spot.Background) to
// its shared image. The names stay as they are, because they are in the
// spot list.
var sharedBackgrounds = map[string]string{
	"aember":          "icons/token/aember-6.webp",
	"aember1":         "icons/token/aember-gem-1.webp",
	"aember2":         "icons/token/aember-gem-2.webp",
	"aember3":         "icons/token/aember-gem-3.webp",
	"aember4":         "icons/token/aember-gem-4.webp",
	"aember5":         "icons/token/aember-gem-5.webp",
	"aember6":         "icons/token/aember-gem-6.webp",
	"armor":           "icons/token/armor.webp",
	"enrage":          "icons/token/enrage.webp",
	"generic-token":   "icons/token/generic-green.webp",
	"key-forged":      "icons/token/key-red-forged.webp",
	"power":           "icons/token/power.webp",
	"stun":            "icons/token/stun.webp",
	"ward":            "icons/token/ward.webp",
	"enhance-aember":  "icons/bonus/aember.webp",
	"enhance-capture": "icons/bonus/capture.webp",
	"enhance-damage":  "icons/bonus/damage.webp",
	"enhance-discard": "icons/bonus/discard.webp",
	"enhance-draw":    "icons/bonus/draw.webp",
	"brobnar":         "art/house/brobnar.webp",
	"dis":             "art/house/dis.webp",
	"ekwidon":         "art/house/ekwidon.webp",
	"geistoid":        "art/house/geistoid.webp",
	"keyraken":        "art/house/keyraken.webp",
	"logos":           "art/house/logos.webp",
	"mars":            "art/house/mars.webp",
	"redemption":      "art/house/redemption.webp",
	"sanctum":         "art/house/sanctum.webp",
	"saurian":         "art/house/saurian.webp",
	"shadows":         "art/house/shadows.webp",
	"skyborn":         "art/house/skyborn.webp",
	"star-alliance":   "art/house/staralliance.webp",
	"unfathomable":    "art/house/unfathomable.webp",
	"untamed":         "art/house/untamed.webp",
}

// sharedLogos maps a board logo name (board.Logos) to its shared image.
var sharedLogos = map[string]string{
	"kf-logo":      "art/logo/keyforge.webp",
	"kf-logo-flat": "art/logo/keyforge-flat.webp",
}

// BackgroundURL returns the URL of a spot background. A background that is
// only bingo's, such as cool-moor, is an embedded file under img/bg.
func BackgroundURL(name string) (string, bool) {
	if p, ok := sharedBackgrounds[name]; ok {
		return assetBase + p, true
	}

	if HasAsset("img/bg/" + name + ".webp") {
		return Asset("img/bg/" + name + ".webp"), true
	}

	return "", false
}

// LogoURL returns the URL of a board logo.
func LogoURL(name string) (string, bool) {
	p, ok := sharedLogos[name]

	return assetBase + p, ok
}

// KeyURL returns the URL of a key token of color, forged or unforged.
func KeyURL(color board.KeyColor, forged bool) string {
	state := "unforged"
	if forged {
		state = "forged"
	}

	return assetBase + "icons/token/key-" + string(color) + "-" + state + ".webp"
}

// The sizes of the images, for the width and height attributes. The page
// keeps the room of an image before it loads. CSS sets the size it shows at.
const (
	// keySize is the size of a key token, 73 pixels square.
	keySize = "73"
	// bgSize is the size of a spot background. The images have about a
	// square shape, and CSS fits each one in its box.
	bgSize = "256"
)

// logoWidth returns the width of a board logo image.
func logoWidth(src string) string {
	if strings.HasSuffix(src, "keyforge-flat.webp") {
		return "816"
	}

	return "640"
}

// logoHeight returns the height of a board logo image.
func logoHeight(src string) string {
	if strings.HasSuffix(src, "keyforge-flat.webp") {
		return "400"
	}

	return "315"
}
