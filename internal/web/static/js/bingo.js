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
      ).then(() => document.fonts.ready).then(() => window.print());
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

    cell(i) {
      return document.getElementById("c" + i)?.dataset ?? {};
    },
  };
})();
