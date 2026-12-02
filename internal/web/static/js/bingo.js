// Board helpers for the Datastar expressions on the board page. Progress
// lives in localStorage under "bingo:<board id>"; the server never sees it.
(() => {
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

  // fitCell sets the largest text size at which every word of the cell fits
  // whole: no word breaks across lines and the text fits the cell's height.
  // Text width scales with the size, so a size found at one cell width holds
  // at any width, print included.
  const fitCell = (cell) => {
    const span = cell.querySelector("span");
    if (!span) {
      return;
    }
    // The fitted class changes the padding, so it goes on before measuring.
    cell.classList.add("fitted");
    cell.classList.remove("tight");
    const style = getComputedStyle(cell);
    const height = cell.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom);
    if (height <= 0) {
      return;
    }
    const fits = (size) => {
      span.style.fontSize = size + "cqi";
      return span.scrollWidth <= span.clientWidth + 0.5 && span.offsetHeight <= height + 0.5;
    };
    if (!fits(minFit)) {
      // A word too long for the cell even at the smallest size may break.
      cell.classList.add("tight");
      span.style.fontSize = minFit + "cqi";
      return;
    }
    let lo = minFit;
    let hi = maxFit;
    while (hi - lo > 0.25) {
      const mid = (lo + hi) / 2;
      if (fits(mid)) {
        lo = mid;
      } else {
        hi = mid;
      }
    }
    span.style.fontSize = lo.toFixed(2) + "cqi";
  };

  // fit sizes the text of every cell once the board font has loaded.
  const fit = () =>
    document.fonts.ready.then(() => document.querySelectorAll(".cell").forEach(fitCell));

  document.addEventListener("DOMContentLoaded", fit);

  // The tz cookie tells the server the player's IANA time zone, so the week
  // changes at the player's Monday midnight. Every keyforge.cards site shares
  // the one cookie:
  //
  //   tz=<IANA zone name>; Domain=keyforge.cards; Path=/; Max-Age=31536000;
  //   SameSite=Lax; Secure
  //
  // The Domain attribute applies only on keyforge.cards and its subdomains: a
  // browser drops a cookie for another domain, as on localhost.
  const syncTimeZone = () => {
    let zone = "";
    try {
      zone = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
    } catch {
      return false;
    }
    if (!zone || zone.length > 64) {
      return false;
    }
    const readZone = () => {
      const c = document.cookie.split("; ").find((p) => p.startsWith("tz="));
      if (c === undefined) {
        return undefined;
      }
      try {
        return decodeURIComponent(c.slice(3));
      } catch {
        return c.slice(3);
      }
    };
    const before = readZone();
    if (before === zone) {
      return false;
    }
    const host = location.hostname;
    const domain = host === "keyforge.cards" || host.endsWith(".keyforge.cards")
      ? "; Domain=keyforge.cards"
      : "";
    document.cookie = "tz=" + zone + domain + "; Path=/; Max-Age=31536000; SameSite=Lax; Secure";
    // True only on a first visit with cookies allowed.
    return before === undefined && readZone() === zone;
  };

  // mondayOf returns the Monday on or before a date, as YYYY-MM-DD.
  const mondayOf = (y, m, d) => {
    const t = new Date(Date.UTC(y, m, d));
    t.setUTCDate(t.getUTCDate() - ((t.getUTCDay() + 6) % 7));
    return t.toISOString().slice(0, 10);
  };

  // A first visit has no cookie, so the server made the page for the UTC
  // week. On the home page, when the local week is another week, load the
  // page again one time with the new cookie. A page of a given week never
  // reloads.
  if (syncTimeZone() && location.pathname === "/" && !location.search) {
    const now = new Date();
    const local = mondayOf(now.getFullYear(), now.getMonth(), now.getDate());
    const utc = mondayOf(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
    if (local !== utc) {
      location.reload();
    }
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
        _cal: false,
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
        pending.map((img) => new Promise((done) => {
          img.addEventListener("load", done, { once: true });
          img.addEventListener("error", done, { once: true });
        })),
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
      return { text: d.spotText, difficulty: d.spotDifficulty, bg: d.spotBg };
    },
  };
})();
