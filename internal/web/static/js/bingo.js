// Board helpers for the Datastar expressions on the board page. Progress
// lives in localStorage under "bingo:<board id>"; the server never sees it.
// The page loads it with defer, before Datastar, so window.bingo is ready
// for the Datastar expressions.
(() => {
  // A page without a board, such as the 404 page, needs nothing here.
  if (!document.getElementById("board") && !document.getElementById("sheets")) {
    return;
  }

  const size = 6;
  const cells = size * size;

  // Every row, column and diagonal, as lists of cell indexes.
  const lines = [];
  for (let i = 0; i < size; i++) {
    const row = [];
    const col = [];
    for (let j = 0; j < size; j++) {
      row.push(i * size + j);
      col.push(j * size + i);
    }
    lines.push(row, col);
  }
  const down = [];
  const up = [];
  for (let i = 0; i < size; i++) {
    down.push(i * size + i);
    up.push(i * size + (size - 1 - i));
  }
  lines.push(down, up);

  const storageKey = (id) => "bingo:" + id;

  // read returns the stored state, or null when there is none or storage is
  // blocked.
  const read = (id) => {
    try {
      const s = JSON.parse(localStorage.getItem(storageKey(id)));
      if (s && typeof s.marks === "string" && s.marks.length === cells) {
        return s;
      }
    } catch {
      // Private mode or bad JSON: start fresh.
    }
    return null;
  };

  // Text sizes for fit, in cqi: percent of the cell's content width.
  const minFit = 6;
  const maxFit = 25;

  // fitCells sets in each cell the largest text size at which every word
  // fits whole: no word breaks across lines and the text fits the cell's
  // height. Text width scales with the size, so a size found at one cell
  // width holds at any width, print included.
  //
  // The cells have a fixed size (aspect-ratio and overflow: hidden), so the
  // text of one cell does not change another cell. Each step of the search
  // sets the size of every cell, then reads every cell. So the browser does
  // one layout for each step, not one for each cell and step.
  const fitCells = (cells) => {
    // The fitted class changes the padding, so it goes on before measuring.
    const items = [];
    for (const cell of cells) {
      const span = cell.querySelector("span");
      if (!span) {
        continue;
      }
      cell.classList.add("fitted");
      cell.classList.remove("tight");
      items.push({ cell, span, height: 0, lo: minFit, hi: maxFit });
    }
    for (const it of items) {
      const style = getComputedStyle(it.cell);
      it.height =
        it.cell.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom);
    }
    // fits sets the size of each item, then tells which items fit.
    const fits = (list, size) => {
      for (const it of list) {
        it.span.style.fontSize = size(it) + "cqi";
      }
      return list.map(
        (it) =>
          it.span.scrollWidth <= it.span.clientWidth + 0.5 &&
          it.span.offsetHeight <= it.height + 0.5,
      );
    };
    const live = items.filter((it) => it.height > 0);
    const atMin = fits(live, () => minFit);
    // A word too long for the cell even at the smallest size may break. Its
    // size stays at minFit.
    const search = live.filter((it, i) => {
      if (!atMin[i]) {
        it.cell.classList.add("tight");
      }
      return atMin[i];
    });
    // Every range starts the same and halves at each step, so all the
    // searches end together.
    while (search.length > 0 && search[0].hi - search[0].lo > 0.25) {
      const ok = fits(search, (it) => (it.lo + it.hi) / 2);
      search.forEach((it, i) => {
        const mid = (it.lo + it.hi) / 2;
        if (ok[i]) {
          it.lo = mid;
        } else {
          it.hi = mid;
        }
      });
    }
    for (const it of search) {
      it.span.style.fontSize = it.lo.toFixed(2) + "cqi";
    }
  };

  // fit sizes the text of every cell once the board font has loaded.
  const fit = () => document.fonts.ready.then(() => fitCells(document.querySelectorAll(".cell")));

  document.addEventListener("DOMContentLoaded", fit);

  // weekOf returns the week number of a YYYY-MM-DD date. Week 1 starts on
  // Monday 2018-11-12, as in the board package.
  const epoch = Date.UTC(2018, 10, 12);
  const weekOf = (day) => {
    const [y, m, d] = day.split("-").map(Number);
    return Math.floor((Date.UTC(y, m - 1, d) - epoch) / (7 * 864e5)) + 1;
  };

  // A first visit has no tz cookie, so the server made the home page for the
  // UTC week. If tz.js wrote a new zone and the local week is another week,
  // the home page loads again, one time each day. A page of a given week
  // never reloads.
  const tz = globalThis.mklvTZ;
  const served = Number(document.getElementById("board")?.dataset.week || 0);
  if (
    tz &&
    tz.changed &&
    location.pathname === "/" &&
    !location.search &&
    served &&
    served !== weekOf(tz.localDay())
  ) {
    tz.reloadOnce("bingo-tz-reload");
  }

  // merge keeps the free cells marked whatever was stored.
  const merge = (marks, initial) =>
    Array.from(marks, (m, i) => (initial[i] === "1" ? "1" : m)).join("");

  window.bingo = {
    // state returns the board's starting signals. initial has a "1" for each
    // free cell.
    state(id, initial) {
      const s = read(id);
      return {
        _id: id,
        _initial: initial,
        _marks: s ? merge(s.marks, initial) : initial,
        _celebrated: s ? Boolean(s.celebrated) : false,
        _sheet: -1,
        _vault: false,
        _confirmReset: false,
      };
    },

    // status is "won" for a board with 3+ keys, "playing" for one with any
    // mark past its free spots, and "" for one never played on this device.
    status(id) {
      const s = read(id);
      if (!s) {
        return "";
      }
      if (this.lines(s.marks) >= 3) {
        return "won";
      }
      return s.marks.split("1").length - 1 > size ? "playing" : "";
    },

    // printWhenLoaded opens the print dialog once every image on the page has
    // loaded, so no board prints with a missing picture.
    printWhenLoaded() {
      const pending = [...document.images].filter((img) => !img.complete);
      Promise.all(
        pending.map(
          (img) =>
            new Promise((done) => {
              img.addEventListener("load", done, { once: true });
              img.addEventListener("error", done, { once: true });
            }),
        ),
      )
        // The boards arrive after page load, so they are sized here.
        .then(fit)
        .then(() => window.print());
    },

    save(id, marks, celebrated) {
      try {
        localStorage.setItem(storageKey(id), JSON.stringify({ marks, celebrated }));
      } catch {
        // Storage is full or blocked; the board still works for this visit.
      }
      globalThis.mklvCalendar?.refresh?.();
    },

    // toggle flips cell i, except a free cell, which stays marked.
    toggle(marks, initial, i) {
      if (i < 0 || i >= cells || initial[i] === "1") {
        return marks;
      }
      return marks.slice(0, i) + (marks[i] === "1" ? "0" : "1") + marks.slice(i + 1);
    },

    // lines counts the complete rows, columns and diagonals.
    lines(marks) {
      return lines.filter((line) => line.every((i) => marks[i] === "1")).length;
    },

    // compact is true on a phone-sized screen, where a tap opens the sheet
    // instead of marking the cell.
    compact() {
      return window.matchMedia("(max-width: 640px)").matches;
    },

    // cell returns the spot of cell i. The spot is in data-spot-* attributes:
    // Datastar runs some data-* attributes, such as data-text, as code.
    cell(i) {
      const d = document.getElementById("c" + i)?.dataset ?? {};
      return { text: d.spotText, difficulty: d.spotDifficulty, bg: d.spotBg, peek: d.mkPeek };
    },
  };

  // The calendar of mklv-ui colors each day by the board of its week.
  globalThis.mklvCalendar = globalThis.mklvCalendar || {};
  globalThis.mklvCalendar.status = (day) => window.bingo.status("w" + weekOf(day));

  // closeOverlays closes the spot sheet and the vault. Their backdrops close
  // them on a click.
  const closeOverlays = () => {
    let closed = false;
    for (const b of document.querySelectorAll(".backdrop")) {
      if (getComputedStyle(b).display !== "none") {
        b.click();
        closed = true;
      }
    }
    return closed;
  };

  // A dialog of the page frame opens over the board: close the overlays.
  document.addEventListener("mklv:open", closeOverlays);

  // Esc closes the spot sheet or the vault.
  document.addEventListener("keydown", (e) => {
    if (e.defaultPrevented || e.key !== "Escape") {
      return;
    }
    if (closeOverlays()) {
      e.preventDefault();
    }
  });
})();
