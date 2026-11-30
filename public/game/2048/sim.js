// 2048's rules, as internal/game/g2048.go plays them: the server plays a
// play's swipes again with these to score it, so any change here must be
// made there too. The rules' numbers come from the server.
"use strict";

(function (root) {
  function Board(seed, rules) {
    this.n = rules.size;
    this.fourIn = rules.four_in;
    this.random = seed >>> 0;
    this.cells = new Array(this.n * this.n).fill(0);
    for (let i = 0; i < rules.start; i++) this.spawn();
  }

  // next is xorshift32, as the server has it.
  Board.prototype.next = function () {
    let x = this.random;
    x = (x ^ (x << 13)) >>> 0;
    x = (x ^ (x >>> 17)) >>> 0;
    x = (x ^ (x << 5)) >>> 0;
    this.random = x;
    return x;
  };

  // spawn puts a new tile on an empty square, counted row by row, and
  // gives where, or -1 when the board is full.
  Board.prototype.spawn = function () {
    const empty = [];
    this.cells.forEach((v, i) => { if (!v) empty.push(i); });
    if (!empty.length) return -1;
    const at = empty[this.next() % empty.length];
    this.cells[at] = this.next() % this.fourIn === 0 ? 4 : 2;
    return at;
  };

  // line is the squares of row or column l, in the order a swipe towards
  // dir packs them.
  Board.prototype.line = function (dir, l) {
    const n = this.n, idx = [];
    for (let k = 0; k < n; k++) {
      if (dir === "L") idx.push(l * n + k);
      else if (dir === "R") idx.push(l * n + n - 1 - k);
      else if (dir === "U") idx.push(k * n + l);
      else idx.push((n - 1 - k) * n + l);
    }
    return idx;
  };

  // swipe slides the board towards dir and gives the sum merged, whether
  // anything moved, and each tile's slide: from, to, and whether it was
  // merged into the tile there.
  Board.prototype.swipe = function (dir) {
    let gained = 0, moved = false;
    const slides = [];
    for (let l = 0; l < this.n; l++) {
      const idx = this.line(dir, l);
      const out = new Array(this.n).fill(0);
      let o = 0, held = 0, heldAt = -1;
      for (const i of idx) {
        const v = this.cells[i];
        if (!v) continue;
        if (held === v) {
          out[o] = v * 2;
          gained += out[o];
          slides.push({ from: heldAt, to: idx[o], merged: false }, { from: i, to: idx[o], merged: true });
          o++;
          held = 0;
        } else {
          if (held) {
            out[o] = held;
            slides.push({ from: heldAt, to: idx[o], merged: false });
            o++;
          }
          held = v;
          heldAt = i;
        }
      }
      if (held) {
        out[o] = held;
        slides.push({ from: heldAt, to: idx[o], merged: false });
      }
      idx.forEach((i, k) => {
        if (this.cells[i] !== out[k]) moved = true;
        this.cells[i] = out[k];
      });
    }
    return { gained, moved, slides };
  };

  // stuck is whether no swipe would move anything.
  Board.prototype.stuck = function () {
    const n = this.n, c = this.cells;
    for (let i = 0; i < c.length; i++) {
      if (!c[i]) return false;
      if (i % n < n - 1 && c[i] === c[i + 1]) return false;
      if (i + n < c.length && c[i] === c[i + n]) return false;
    }
    return true;
  };

  Board.prototype.best = function () {
    return Math.max(...this.cells);
  };

  root.Game2048 = { Board };
})(typeof window !== "undefined" ? window : globalThis);
