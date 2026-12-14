package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// The checks of the mklv-ui page frame: the header, the menu, the dialogs,
// the themes and the modes.

// scheme sets the system color scheme of the browser: "dark" or "light".
func (c *checker) scheme(mode string) {
	c.must(chromedp.Run(c.ctx, emulation.SetEmulatedMedia().WithFeatures(
		[]*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: mode}},
	)))
}

// clearCookies removes the theme cookies, so the page has the defaults.
func (c *checker) clearCookies() {
	c.must(chromedp.Run(c.ctx, network.ClearBrowserCookies()))
}

// header checks the parts of the header, left to right.
func (c *checker) header() {
	c.clearCookies()
	c.open("/")

	got := c.eval(`(() => {
		const h = document.getElementById('mk-header');
		if (!h) return 'no header';
		const mark = h.querySelector('a.mk-mark');
		const svg = mark?.querySelector('svg rect');
		const logo = h.querySelector('.mk-brand .mk-logo-text');
		const name = h.querySelector('.mk-brand .mk-name')?.textContent.trim();
		const parts = [
			mark?.href === 'https://keyforge.cards/' ? 'mark' : 'no mark link',
			svg && svg.getAttribute('fill') === 'var(--primary-container)' ? 'themed svg' : 'no themed svg',
			logo && logo.textContent === 'KF Cards' && getComputedStyle(logo).fontFamily.includes('TeutonFett') && logo.nextElementSibling?.classList.contains('mk-brand-sep') ? 'logo' : 'no logo',
			name === 'Bingo' ? 'Bingo' : 'name ' + name,
			h.querySelector('.mk-brand')?.getAttribute('href') === '/' ? 'home' : 'no home',
			h.querySelector('.mk-middle .mk-datenav') ? 'datenav' : 'no datenav',
			h.querySelector('#mk-menu-button') ? 'menu' : 'no menu',
			getComputedStyle(h).position,
		];
		return parts.join(' ');
	})()`)
	c.expect("header has the mark, logo, name, date navigation and menu",
		got == "mark themed svg logo Bingo home datenav menu sticky", got)

	// The mark takes the colors of the theme at once.
	fill := func() string {
		return c.eval(`getComputedStyle(document.querySelector('.mk-mark svg rect')).fill`)
	}
	before := fill()
	c.eval(`(() => { mklvTheme.set('untamed'); return '' })()`)
	c.wait(200 * time.Millisecond)
	after := fill()
	c.expect("the key icon follows the theme", before != after && after != "", before+" → "+after)
	c.eval(`(() => { mklvTheme.set('default'); return '' })()`)

	if c.w.mobile {
		hidden := c.eval(`getComputedStyle(document.querySelector('.mk-actions')).display`)
		c.expect("phone header hides the page icons", hidden == "none", hidden)
		c.click("#mk-menu-button")
		shown := c.eval(
			`(() => { const m = document.getElementById('mk-menu'); return m.matches(':popover-open') + ' ' + [...m.querySelectorAll('.mk-item')].filter(e => e.offsetParent !== null).map(e => e.textContent.trim()).join('|') })()`,
		)
		c.expect("menu button opens the menu with Sign in, then the page items",
			shown == "true Sign in|Print boards|Feedback|About|Theme|How to play",
			shown)
		c.shot("menu")
		c.eval(`(() => { document.getElementById('mk-menu').hidePopover(); return '' })()`)

		return
	}

	icons := c.eval(
		`[...document.querySelectorAll('.mk-actions .mk-icon-btn')].filter(e => e.offsetParent !== null).map(e => e.id).join(',')`,
	)
	c.expect("desk header shows the page icons", icons == "print-open", icons)

	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(700, c.w.h, 1, false)))
	c.wait(300 * time.Millisecond)
	folded := c.eval(
		`getComputedStyle(document.querySelector('.mk-actions')).display + ' ' + getComputedStyle(document.querySelector('.mk-page-items')).display`,
	)
	c.expect("below 720px the page icons move into the menu", folded == "none flex", folded)
	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, c.w.h, 2, false)))
	c.wait(300 * time.Millisecond)
}

// themeDialog checks that a tile applies its theme at once, that the dialog
// stays open, that the mode switch works, and that the favicon follows.
func (c *checker) themeDialog() {
	c.clearCookies()
	c.open("/")
	c.eval(
		`(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: 't', bubbles: true})); return '' })()`,
	)
	c.wait(300 * time.Millisecond)

	open := c.eval(`String(document.getElementById('mk-theme').open)`)
	tiles := c.eval(`String(document.querySelectorAll('#mk-theme .mk-tile').length)`)
	c.expect(
		"t opens the theme dialog with 17 tiles",
		open == "true" && tiles == "17",
		open+" "+tiles,
	)

	pressed := c.eval(
		`document.querySelector('#mk-theme .mk-tile[aria-pressed=true]')?.dataset.mkTile || ''`,
	)
	c.expect("the default tile is pressed", pressed == "default", pressed)

	// Each tile shows its own colors.
	bgs := c.eval(
		`new Set([...document.querySelectorAll('#mk-theme .mk-tile-mark svg rect')].map(r => getComputedStyle(r).fill)).size + ''`,
	)
	c.expect("each tile has its own key colors", bgs == "17", bgs)

	c.jsClick(`#mk-theme .mk-tile[data-mk-tile="logos"]`)

	got := c.eval(
		`[document.documentElement.dataset.theme, document.getElementById('mk-theme').open, document.cookie.includes('kf-theme=logos'), document.querySelector('link[rel~=icon]').getAttribute('href')].join(' ')`,
	)
	c.expect("a tile applies its theme, and the dialog stays open",
		strings.HasPrefix(got, "logos true true /static/mklv-theme/favicon/logos-"), got)
	c.expect("the favicon has its version",
		strings.Contains(got, ".svg?v="), got)
	c.shot("theme-dialog")

	c.jsClick(`#mk-theme input[data-mk-mode][value="light"]`)
	mode := c.eval(
		`document.documentElement.dataset.mode + ' ' + document.querySelector('#mk-theme .mk-tile').dataset.mode + ' ' + document.cookie.includes('kf-theme-mode=light') + ' ' + document.querySelector('link[rel~=icon]').getAttribute('href').includes('logos-light')`,
	)
	c.expect(
		"the mode switch sets light mode, the tiles and the favicon",
		mode == "light light true true",
		mode,
	)
	c.shot("theme-dialog-light")

	c.jsClick(`#mk-theme input[data-mk-mode][value="dark"]`)
	mode = c.eval(`document.documentElement.dataset.mode`)
	c.expect("the mode switch sets dark mode", mode == "dark", mode)

	c.jsClick(`#mk-theme [data-mk-close]`)
	closed := c.eval(`String(document.getElementById('mk-theme').open)`)
	c.expect("the close button closes the theme dialog", closed == "false", closed)
	c.clearCookies()
}

// aboutDialog checks the About dialog: the disclaimer, the privacy section
// and the source link.
func (c *checker) aboutDialog() {
	c.open("/")
	c.click("#mk-menu-button")
	c.jsClick(`#mk-menu [data-mk-open="mk-about"]`)

	got := c.eval(
		`(() => { const d = document.getElementById('mk-about'); if (!d.open) return 'closed'; const t = d.innerText; return ['Ghost Galaxy', 'Privacy policy', 'Terms of use', 'Unofficial fan site', 'Source code'].filter(w => !t.includes(w)).join(',') || 'all' })()`,
	)
	c.expect("About shows the Ghost Galaxy notice, the privacy and the source", got == "all", got)

	links := c.eval(
		`[...document.querySelectorAll('#mk-about a')].filter(a => ['https://keyforge.cards/privacy', 'https://keyforge.cards/terms'].includes(a.href)).map(a => a.textContent.trim()).join('|')`,
	)
	c.expect(
		"About links the privacy policy and the terms of use",
		links == "Privacy policy|Terms of use",
		links,
	)
	c.shot("about")
	c.eval(
		`(() => { document.querySelector('#mk-about a[href="https://keyforge.cards/terms"]').scrollIntoView({block: 'center'}); return '' })()`,
	)
	c.wait(200 * time.Millisecond)
	c.shot("about-links")
	c.eval(`(() => { document.getElementById('mk-about').close(); return '' })()`)

	foot := c.eval(`String(document.querySelectorAll('footer').length)`)
	c.expect("the page has no footer", foot == "0", foot)
}

// helpDialog checks that ? opens How to play and the keys.
func (c *checker) helpDialog() {
	c.open("/")
	c.eval(
		`(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: '?', bubbles: true})); return '' })()`,
	)
	c.waitFor("help opens", `document.querySelector('#mk-help .rules li') !== null`)
	got := c.eval(
		`(() => { const d = document.getElementById('mk-help'); return d.open + ' ' + d.querySelectorAll('.mk-keys kbd').length })()`,
	)
	c.expect(
		"? opens How to play with the rules and the keys",
		strings.HasPrefix(got, "true ") && got != "true 0",
		got,
	)
	c.shot("help")
	c.eval(`(() => { document.getElementById('mk-help').close(); return '' })()`)
}

// modes renders the page in dark and in light with no cookie: the System
// default follows the browser. It takes the screenshots of both modes.
func (c *checker) modes() {
	for _, mode := range []string{"dark", "light"} {
		c.clearCookies()
		c.scheme(mode)
		c.open("/")
		got := c.eval(
			`document.documentElement.dataset.mode + ' ' + String(document.querySelectorAll('#board .grid .cell').length === 36)`,
		)
		c.expect(fmt.Sprintf("system %s mode renders the page", mode), got == mode+" true", got)

		// The body and the header use the theme surface of the mode.
		bg := c.eval(
			`(() => { const kind = (el) => { const [r, g, b] = getComputedStyle(el).backgroundColor.match(/\d+/g).map(Number); return (r + g + b) / 3 < 128 ? 'dark' : 'light' }; return kind(document.body) + ' ' + kind(document.getElementById('mk-header')) })()`,
		)
		c.expect(fmt.Sprintf("%s mode has a %s surface", mode, mode), bg == mode+" "+mode, bg)
		c.shot("home-" + mode)
		c.open("/week/1")
		c.jsClick(".mk-datenav-pick")
		c.shot("calendar-" + mode)
	}

	c.scheme("dark")
}

// noScriptMode checks the CSS alone: without data-mode, the light media
// query gives the light surface, so the page has no flash before the
// script.
func (c *checker) noScriptMode() {
	c.scheme("light")
	c.open("/")
	got := c.eval(
		`(() => { const r = document.documentElement; delete r.dataset.mode; delete r.dataset.theme; const s = getComputedStyle(r).getPropertyValue('--surface').trim(); r.dataset.mode = 'dark'; const d = getComputedStyle(r).getPropertyValue('--surface').trim(); return s + ' ' + d })()`,
	)
	parts := strings.Fields(got)
	c.expect(
		"the CSS follows the system mode before the script",
		len(parts) == 2 && parts[0] != parts[1],
		got,
	)
	c.scheme("dark")
}

// notFound checks the 404 page: the board of this week with the notice at
// the top, at the same URL, with the header and a favicon.
func (c *checker) notFound() {
	c.open("/no-such-page")
	got := c.eval(
		`[location.pathname, document.querySelector('#mk-header') !== null, document.querySelector('.mk-not-found-note')?.textContent, document.querySelector('link[rel~=icon]') !== null, document.querySelector('main') !== null].join(' ')`,
	)
	c.expect(
		"the 404 page is the board with the notice and a favicon",
		got == "/no-such-page true Page not found true true",
		got,
	)
	c.shot("404")
}

// scrolledHeader checks that the phone header is one line after a scroll
// down, and that it stays at the top. The board fits a tall phone screen, so the
// check uses a short one, where the page scrolls.
func (c *checker) scrolledHeader() {
	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, 560, 2, c.w.mobile)))
	defer func() {
		c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, c.w.h, 2, c.w.mobile)))
	}()
	c.open("/")
	c.eval(`(() => { window.scrollTo(0, 900); return '' })()`)
	c.wait(400 * time.Millisecond)
	got := c.eval(
		`(() => { const b = document.querySelector('.mk-brand'); const q = document.querySelector('.mk-datenav-pick').getBoundingClientRect(); const m = document.getElementById('mk-menu-button').getBoundingClientRect(); const h = document.getElementById('mk-header').getBoundingClientRect(); return (b.offsetParent === null ? 'hidden' : 'shown') + ' ' + (Math.abs((q.top + q.bottom) / 2 - (m.top + m.bottom) / 2) < 6 ? 'inline' : 'apart') + ' ' + (Math.abs(h.top) < 1 ? 'top' : 'moved ' + h.top) })()`,
	)
	c.expect("scrolled phone header is one line at the top", got == "hidden inline top", got)
	c.shot("scrolled")
	c.eval(`(() => { window.scrollTo(0, 0); return '' })()`)
	c.wait(400 * time.Millisecond)
	got = c.eval(`document.querySelector('.mk-brand').offsetParent === null ? 'hidden' : 'shown'`)
	c.expect("phone header at the top shows the site name", got == "shown", got)
}

// headerOneLine checks that the desk header is one line at each width.
func (c *checker) headerOneLine() {
	for _, w := range []int64{740, 800, 860, 900, 1000, 1100, 1200, 1300} {
		c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(w, c.w.h, 2, false)))
		c.open("/")
		got := c.eval(
			`(() => { const mid = (e) => { const r = e.getBoundingClientRect(); return r.width ? (r.top + r.bottom) / 2 : null }; const els = [document.querySelector('.mk-mark'), document.querySelector('.mk-brand'), document.querySelector('.mk-datenav-pick'), document.querySelector('.mk-datenav-random'), ...document.querySelectorAll('.mk-actions .mk-icon-btn, #mk-menu-button')].filter(e => e && mid(e) !== null && e.offsetParent !== null); const ms = els.map(mid); const off = els.filter((e, i) => Math.abs(ms[i] - ms[2]) > 8).map(e => e.id || e.className); return off.length ? 'off: ' + off.join(' ') : 'one line' })()`,
		)
		c.expect(fmt.Sprintf("header is one line at %dpx", w), got == "one line", got)
	}

	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, c.w.h, 2, c.w.mobile)))
}
