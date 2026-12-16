// Command uicheck drives the board page in headless Chrome and checks the
// parts that the Go tests do not reach: the page frame, the week navigation,
// the marks, the spot sheet, the vault, the print dialog and the print page,
// at a desk width and a phone width. Run it with `mage ui:check`, which
// starts a local server against a test database.
//
// It is its own module, so the site's module does not depend on chromedp.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

func main() {
	base := flag.String("base", "http://localhost:8080", "the URL of the site")
	out := flag.String("out", "tmp/ui", "the directory for the screenshots")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o750); err != nil {
		fmt.Println("ERROR", err)
		os.Exit(1)
	}

	failed := false
	for _, w := range []width{{"wide", 1280, 900, false}, {"narrow", 390, 844, true}} {
		if !run(*base, *out, w) {
			failed = true
		}
	}

	if failed {
		fmt.Println("FAILED")
		os.Exit(1)
	}

	fmt.Println("ALL UI CHECKS PASS")
}

// width is one screen size.
type width struct {
	name   string
	w, h   int64
	mobile bool
}

// checker runs the checks at one width.
type checker struct {
	ctx    context.Context
	base   string
	out    string
	w      width
	failed bool
}

func run(base, out string, w width) bool {
	actx, cancel := chromedp.NewExecAllocator(
		context.Background(),
		chromedp.DefaultExecAllocatorOptions[:]...)
	defer cancel()

	ctx, cancel := chromedp.NewContext(actx)
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	c := &checker{ctx: ctx, base: base, out: out, w: w}

	chromedp.ListenTarget(ctx, func(ev any) {
		switch e := ev.(type) {
		case *runtime.EventConsoleAPICalled:
			if e.Type == "error" {
				for _, a := range e.Args {
					c.fail("console error", string(a.Value)+" "+a.Description)
				}
			}
		case *runtime.EventExceptionThrown:
			c.fail(
				"exception",
				e.ExceptionDetails.Text+" "+e.ExceptionDetails.Exception.Description,
			)
		case *page.EventJavascriptDialogOpening:
			c.fail("browser dialog", e.Message)
			go func() {
				_ = chromedp.Run(ctx, page.HandleJavaScriptDialog(false))
			}()
		}
	})

	var guard *liveGuard
	if localSite(base) {
		guard = newLiveGuard([]string{base}, accountStubs)
		c.must(guard.start(ctx))
	}

	c.must(chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(w.w, w.h, 2, w.mobile)))
	c.scheme("dark")

	c.boardRenders()
	c.marks()
	c.vault()
	c.weekNav()
	c.calendar()
	c.randomWeek()
	c.printDialog()
	c.printPage()
	c.feedbackForm()
	c.header()
	c.themeDialog()
	c.aboutDialog()
	c.helpDialog()
	c.noScriptMode()
	c.notFound()
	c.modes()

	if w.mobile {
		c.scrolledHeader()
	} else {
		c.headerOneLine()
	}

	c.noLiveRequests(guard)

	return !c.failed
}

func (c *checker) fail(label, got string) {
	c.failed = true
	fmt.Printf("FAIL %s %s: %s\n", c.w.name, label, got)
}

func (c *checker) expect(label string, ok bool, got string) {
	if !ok {
		c.fail(label, got)

		return
	}

	fmt.Printf("PASS %s %s: %s\n", c.w.name, label, got)
}

func (c *checker) must(err error) {
	if err != nil {
		fmt.Printf("ERROR %s: %v\n", c.w.name, err)
		os.Exit(1)
	}
}

func (c *checker) wait(d time.Duration) { c.must(chromedp.Run(c.ctx, chromedp.Sleep(d))) }

func (c *checker) eval(js string) string {
	var s string
	c.must(chromedp.Run(c.ctx, chromedp.Evaluate(js, &s)))

	return s
}

// open loads a page and waits for the body. It does not wait for the load
// event: the images come from the public bucket, and a slow bucket would
// hold every step.
func (c *checker) open(path string) {
	c.must(chromedp.Run(
		c.ctx,
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, _, errText, _, err := page.Navigate(c.base + path).Do(ctx)
			if err == nil && errText != "" {
				err = fmt.Errorf("navigate %s: %s", path, errText)
			}

			return err
		}),
		chromedp.WaitReady("body"),
	))
	c.wait(900 * time.Millisecond)
}

func (c *checker) shot(name string) {
	var b []byte
	c.must(
		chromedp.Run(c.ctx, chromedp.Sleep(400*time.Millisecond), chromedp.CaptureScreenshot(&b)),
	)
	c.must(os.WriteFile(filepath.Join(c.out, c.w.name+"-"+name+".png"), b, 0o600))
}

func (c *checker) click(sel string) {
	c.must(chromedp.Run(c.ctx, chromedp.Click(sel, chromedp.ByQuery)))
	c.wait(900 * time.Millisecond)
}

// jsClick clicks the first element that matches the selector with a script,
// so a missing element fails the check at once instead of waiting.
func (c *checker) jsClick(sel string) {
	ok := c.eval(
		`(() => { const e = document.querySelector('` + sel + `'); if (!e) return 'missing'; e.click(); return 'ok' })()`,
	)
	if ok != "ok" {
		c.fail("click "+sel, ok)

		return
	}

	c.wait(900 * time.Millisecond)
}

// key sends a key to the page, as a person types it.
func (c *checker) key(k string) {
	c.eval(
		`(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: '` + k + `', bubbles: true, cancelable: true})); return '' })()`,
	)
	c.wait(900 * time.Millisecond)
}

// waitFor runs a script every 100 ms until it returns true, for up to 8
// seconds. It fails the check named label if the script never returns true.
func (c *checker) waitFor(label, js string) {
	for range 80 {
		var ok bool
		c.must(chromedp.Run(c.ctx, chromedp.Evaluate(js, &ok)))
		if ok {
			return
		}

		c.wait(100 * time.Millisecond)
	}

	c.fail(label, "timed out: "+js)
}

// clearStorage removes the marks of every board.
func (c *checker) clearStorage() {
	c.eval(`(() => { localStorage.clear(); return '' })()`)
}

// week returns the week of the page from the date navigation, or 0.
func (c *checker) week() int {
	n, _ := strconv.Atoi(strings.TrimPrefix(
		c.eval(`document.querySelector('.mk-datenav-pick span')?.textContent || ''`), "Week "))

	return n
}

// boardRenders checks that the board shows its title, its 36 spots with
// text, its 3 key slots and one h1.
func (c *checker) boardRenders() {
	c.open("/")
	c.clearStorage()
	c.open("/")

	got := c.eval(`(() => {
		const cells = [...document.querySelectorAll('#board .grid .cell')];
		const text = cells.filter(e => e.textContent.trim() !== '').length;
		const keys = [...document.querySelectorAll('#board .key')].filter(k => getComputedStyle(k).display !== 'none').length;
		const title = document.querySelector('h1.title')?.textContent.replace(/\s+/g, ' ').trim() || '';
		return [cells.length, text, keys, document.querySelectorAll('h1').length, title.startsWith('The ') ? 'title' : 'no title'].join(' ');
	})()`)
	c.expect("the board has 36 spots with text, 3 key slots, one h1 and a title",
		got == "36 36 3 1 title", got)

	fitted := c.eval(`String(document.querySelectorAll('#board .cell.fitted').length)`)
	c.expect("bingo.js fits the text of every spot", fitted == "36", fitted)

	sizes := c.eval(
		`[...document.images].filter(i => !i.getAttribute('width') || !i.getAttribute('height')).map(i => i.className || i.src).join(',') || 'all sized'`,
	)
	c.expect("every image has a width and a height", sizes == "all sized", sizes)

	c.shot("board")
}

// marks checks that a spot marks and unmarks, that the marks stay after a
// reload, and that a phone opens the spot sheet first.
func (c *checker) marks() {
	c.open("/")
	c.clearStorage()
	c.open("/")

	if c.w.mobile {
		c.jsClick(`#board button.cell`)
		sheet := c.eval(
			`getComputedStyle(document.querySelector('.sheet').parentElement).display + ' ' + (document.querySelector('.sheet-text').textContent.trim() !== '')`,
		)
		c.expect("a tap opens the spot sheet with its text", sheet == "flex true", sheet)
		c.shot("sheet")
		c.jsClick(`.sheet button.primary`)
	} else {
		c.click(`#board button.cell`)
	}

	marked := c.eval(
		`String(document.querySelector('#board button.cell').classList.contains('marked'))`,
	)
	c.expect("the spot is marked", marked == "true", marked)

	c.open(c.eval(`location.pathname`))
	kept := c.eval(
		`String(document.querySelector('#board button.cell').classList.contains('marked')) + ' ' + Object.keys(localStorage).filter(k => k.startsWith('bingo:w')).length`,
	)
	c.expect("the mark stays after a reload, under bingo:<board id>", kept == "true 1", kept)

	c.jsClick(`.board-tools button.link`)
	ask := c.eval(
		`getComputedStyle(document.querySelector('.reset-ask')).display + ' ' + getComputedStyle(document.querySelector('.board-tools button.link')).display`,
	)
	c.expect("the reset asks in the page and hides its button", ask == "inline-flex none", ask)
	c.shot("reset-ask")
	c.jsClick(`.reset-ask button:not(.mk-primary)`)
	back := c.eval(
		`getComputedStyle(document.querySelector('.reset-ask')).display + ' ' + document.querySelector('#board button.cell').classList.contains('marked')`,
	)
	c.expect("Cancel closes the question and keeps the marks", back == "none true", back)

	c.jsClick(`.board-tools button.link`)
	c.jsClick(`.reset-ask button.mk-primary`)
	cleared := c.eval(
		`getComputedStyle(document.querySelector('.reset-ask')).display + ' ' + document.querySelector('#board button.cell').classList.contains('marked')`,
	)
	c.expect("Clear removes the mark and closes the question", cleared == "none false", cleared)

	c.key("Escape")
}

// vault checks that the third line opens the vault and forges the keys.
func (c *checker) vault() {
	c.open("/")
	c.clearStorage()
	c.open("/")

	// Mark every spot of the first three rows. The free spots start marked.
	c.eval(`(() => {
		const m = document.querySelector('#board');
		for (const b of [...m.querySelectorAll('.grid .cell')].slice(0, 18)) {
			if (b.tagName === 'BUTTON' && !b.classList.contains('marked')) {
				if (bingo.compact()) { b.click(); document.querySelector('.sheet button.primary').click(); } else { b.click(); }
			}
		}
		return '';
	})()`)
	c.wait(time.Second)

	got := c.eval(
		`getComputedStyle(document.querySelector('.vault').parentElement).display + ' ' + document.querySelectorAll('#board .key.forged').length + ' ' + document.querySelector('.key-count').textContent`,
	)
	c.expect("three lines open the vault and forge 3 keys", got == "flex 3 3 keys forged", got)
	c.shot("vault")

	c.jsClick(`.vault button.primary`)
	closed := c.eval(`getComputedStyle(document.querySelector('.vault').parentElement).display`)
	c.expect("Keep playing closes the vault", closed == "none", closed)

	status := c.eval(`mklvCalendar.status(new Date().toLocaleDateString('en-CA'))`)
	c.expect("the calendar status of this week is won", status == "won", status)
	c.clearStorage()
}

// weekNav checks the date navigation: This week is off on the current week,
// the previous link and the ← key step a week, and This week goes home.
func (c *checker) weekNav() {
	c.open("/")
	current := c.week()
	today := c.eval(
		`(() => { const t = document.querySelector('.mk-datenav-today'); return t.tagName + ' ' + t.disabled + ' ' + t.textContent.trim() })()`,
	)
	c.expect(
		"This week is there and off on the current week",
		today == "BUTTON true This week",
		today,
	)

	next := c.eval(`document.querySelector('.mk-datenav .mk-next').tagName`)
	c.expect("the current week has no next link", next == "BUTTON", next)

	c.key("ArrowLeft")
	prev := c.eval(`location.pathname`)
	c.expect("← goes to the previous week", prev == fmt.Sprintf("/week/%d", current-1), prev)

	title := c.eval(`document.title`)
	c.expect("a week page has the week in its title",
		strings.HasPrefix(title, fmt.Sprintf("Week %d (", current-1)), title)

	c.key("ArrowRight")
	back := c.eval(`location.pathname`)
	c.expect("→ goes to the next week", back == fmt.Sprintf("/week/%d", current), back)

	c.open(fmt.Sprintf("/week/%d", current-2))
	c.jsClick(`a.mk-datenav-today`)
	home := c.eval(`location.pathname`)
	c.expect("This week goes to the home page", home == "/", home)
}

// calendar checks the week picker: rows from Monday, the week of the page
// marked whole, a month button, and a day that opens its week.
func (c *checker) calendar() {
	c.open("/week/100")
	c.jsClick(`.mk-datenav-pick`)

	got := c.eval(`(() => {
		const p = document.getElementById('mk-calendar-pop');
		const labels = [...p.querySelectorAll('.mk-cal-label')].map(e => e.textContent).join('');
		return p.matches(':popover-open') + ' ' + labels + ' ' + (p.querySelectorAll('.mk-day.mk-selected').length > 0) + ' ' + p.querySelectorAll('.mk-cal-legend .mk-swatch').length;
	})()`)
	c.expect("the calendar opens with rows from Monday, the week marked and a legend",
		got == "true MTWTFSS true 2", got)
	c.shot("calendar")

	title := c.eval(`document.querySelector('.mk-cal-title').textContent`)
	c.jsClick(`.mk-cal-head [data-mk-cal-month]`)
	c.waitFor("the month button loads a month",
		`document.querySelector('.mk-cal-title').textContent !== `+strconv.Quote(title))

	c.jsClick(`.mk-calendar a.mk-day`)
	path := c.eval(`location.pathname`)
	c.expect("a day opens the board of its week", strings.HasPrefix(path, "/week/"), path)
}

// randomWeek checks that r goes to the board of a random week.
func (c *checker) randomWeek() {
	c.open("/")
	c.key("r")
	c.waitFor("r goes to a week", `location.pathname.startsWith('/week/')`)

	got := c.eval(`String(document.querySelectorAll('#board .grid .cell').length)`)
	c.expect("a random week shows its board", got == "36", got)
}

// printDialog checks that the Print action opens the print dialog.
func (c *checker) printDialog() {
	c.open("/")

	c.jsClick(`#print-open`)

	got := c.eval(
		`document.getElementById('print').open + ' ' + document.querySelector('#print input[name=count]').value`,
	)
	c.expect("Print boards opens the print dialog", got == "true 2", got)
	c.shot("print-dialog")
	c.jsClick(`#print [data-mk-close]`)

	closed := c.eval(`String(document.getElementById('print').open)`)
	c.expect("the close button closes the print dialog", closed == "false", closed)
}

// printPage checks that the print page makes its boards with QR codes on
// the production host, and has one h1.
func (c *checker) printPage() {
	// The print page calls window.print() when the images load. Turn it off.
	c.must(chromedp.Run(c.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		_, err := page.AddScriptToEvaluateOnNewDocument(`window.print = () => {}`).Do(ctx)

		return err
	})))
	c.open("/print?count=3&layout=landscape")
	c.waitFor(
		"the print page makes its boards",
		`document.querySelectorAll('.print-board').length === 3`,
	)

	got := c.eval(
		`[document.querySelectorAll('.sheet-page').length, document.querySelectorAll('h1').length, document.querySelectorAll('.print-qr svg.qr').length, [...document.querySelectorAll('.print-qr .url')].every(u => u.textContent.startsWith('https://bingo.keyforge.cards/b/'))].join(' ')`,
	)
	c.expect("3 boards on 2 pages, one h1, a QR code to the production host each",
		got == "2 1 3 true", got)
	c.shot("print-page")
}

// feedbackForm checks that the feedback form names the board.
func (c *checker) feedbackForm() {
	c.open("/week/7")
	got := c.eval(`document.getElementById('feedback-form')?.dataset.board || 'none'`)
	c.expect("the feedback form sends the board", got == "w7", got)
}

// noLiveRequests fails the run for each live request that the guard
// blocked, and for each request to /api/me (noMeRequests).
func (c *checker) noLiveRequests(g *liveGuard) {
	if g == nil {
		return
	}

	if hits := g.blocked(); len(hits) > 0 {
		c.fail("no request to a live "+liveDomain+" host", strings.Join(hits, " "))
	}

	c.noMeRequests(g)
}

// noMeRequests checks that a signed-out page sends no request to /api/me
// of login: only a page with the sign-in hint cookie asks it.
func (c *checker) noMeRequests(g *liveGuard) {
	if g == nil {
		return
	}

	asks := g.meAsks()
	c.expect("no request to /api/me while signed out", len(asks) == 0, strings.Join(asks, " "))
}
