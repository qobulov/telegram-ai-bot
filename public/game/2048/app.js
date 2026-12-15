// 2048. The server gives each play its seed and rules and, at the end,
// plays the swipes sent again on the same board to count the score; the
// score shown while playing is the page's own count of the same rules.
"use strict";

(function () {
  const $ = (id) => document.getElementById(id);

  const texts = {
    uz: {
      lead: "Plitkalarni surib, bir xillarini qo'shing va 2048 ga yeting!",
      rule1: "Barmoq bilan istalgan tomonga suring: hamma plitka o'sha tomonga siljiydi.",
      rule2: "Ikki bir xil plitka to'qnashsa, bitta katta plitkaga aylanadi va ochko beradi.",
      rule3: "Bo'sh joy qolmasa o'yin tugaydi. Eng yuqori ochko reytingga chiqadi.",
      play: "O'ynash", table: "Reyting", score: "Ochko", best: "Rekord", hint: "Suring: ← ↑ → ↓",
      end: "Yakunlash", resend: "Qayta yuborish", won: "2048! Zo'r!", keep: "Davom etish", again: "Yana o'ynash", share: "Ulashish",
      over: "Yurish qolmadi", ended: "O'yin yakunlandi", tile: (n) => `Eng katta plitka: ${n}`,
      checking: "Natija tekshirilmoqda…", best_: "🏆 Yangi rekord!", notBest: (n) => `${n} ochko. Rekordingiz bundan yuqori.`,
      zero: "Hali ochko yo'q. Yana urinib ko'ring!", noSession: "O'yinni Telegram'dagi «Play» tugmasidan oching.",
      session: "O'yin havolasi eskirdi. Telegram'da «Play» ni qaytadan bosing.",
      implausible: "Bu natija qabul qilinmadi.", unavailable: "Aloqa yo'q. Qaytadan urinib ko'ring.",
    },
    ru: {
      lead: "Сдвигайте плитки, соединяйте одинаковые и дойдите до 2048!",
      rule1: "Проведите пальцем в любую сторону: все плитки сдвинутся туда.",
      rule2: "Две одинаковые плитки сливаются в одну побольше и дают очки.",
      rule3: "Игра кончается, когда нет хода. Лучший счёт попадает в рейтинг.",
      play: "Играть", table: "Рейтинг", score: "Счёт", best: "Рекорд", hint: "Свайп: ← ↑ → ↓",
      end: "Завершить", resend: "Отправить снова", won: "2048! Отлично!", keep: "Продолжить", again: "Ещё раз", share: "Поделиться",
      over: "Ходов больше нет", ended: "Игра завершена", tile: (n) => `Лучшая плитка: ${n}`,
      checking: "Проверяем результат…", best_: "🏆 Новый рекорд!", notBest: (n) => `${n} очков. Ваш рекорд выше.`,
      zero: "Очков пока нет. Попробуйте ещё!", noSession: "Откройте игру кнопкой «Play» в Telegram.",
      session: "Ссылка на игру устарела. Нажмите «Play» в Telegram ещё раз.",
      implausible: "Этот результат не принят.", unavailable: "Нет связи. Попробуйте ещё раз.",
    },
    en: {
      lead: "Slide the tiles, join the equal ones and reach 2048!",
      rule1: "Swipe any way: every tile slides that way.",
      rule2: "Two equal tiles that meet become one bigger tile and score points.",
      rule3: "It ends when no move is left. Your best score goes on the leaderboard.",
      play: "Play", table: "Leaderboard", score: "Score", best: "Best", hint: "Swipe: ← ↑ → ↓",
      end: "Finish", resend: "Send again", won: "2048! Brilliant!", keep: "Keep going", again: "Play again", share: "Share",
      over: "No moves left", ended: "Game finished", tile: (n) => `Biggest tile: ${n}`,
      checking: "Checking the result…", best_: "🏆 New best!", notBest: (n) => `${n} points. Your best is higher.`,
      zero: "No points yet. Try again!", noSession: "Open the game from its «Play» button in Telegram.",
      session: "The game's link has expired. Press «Play» in Telegram again.",
      implausible: "This result was not accepted.", unavailable: "No connection. Please try again.",
    },
  };
  const language = (navigator.language || "").toLowerCase().slice(0, 2);
  const t = texts[language] || texts.uz;
  document.documentElement.lang = texts[language] ? language : "uz";
  for (const node of document.querySelectorAll("[data-t]")) node.textContent = t[node.dataset.t];
  const session = new URLSearchParams(location.search).get("s") || "";
  const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const SLIDE_MS = reduced ? 0 : 110;

  function show(id) {
    for (const screen of document.querySelectorAll(".screen")) screen.hidden = screen.id !== id;
  }

  async function api(body) {
    const response = await fetch("/api/game", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...deviceHeaders() },
      body: JSON.stringify(body),
    });
    const data = await response.json().catch(() => ({ error: "unavailable" }));
    if (!response.ok || data.error) throw new Error(data.error || "unavailable");
    return data;
  }

  function problem(error) {
    return { session: t.session, implausible: t.implausible }[error.message] || t.unavailable;
  }

  // the best score on this phone, a nicety: the leaderboard is the server's
  function storedBest() {
    try { return Number(localStorage.getItem("g2048-best")) || 0; } catch (_) { return 0; }
  }
  function storeBest(n) {
    try { localStorage.setItem("g2048-best", String(n)); } catch (_) { /* private mode */ }
  }

  // ---------- the board ----------

  const tilesBox = $("tiles");
  let play = null;

  function buildCells(n) {
    const cells = document.querySelector(".cells");
    cells.textContent = "";
    for (let i = 0; i < n * n; i++) cells.append(document.createElement("i"));
    $("board").style.setProperty("--n", n);
  }

  function tileClass(value) {
    const digits = String(value).length;
    return `tile ${value > 2048 ? "vmax" : "v" + value}${digits >= 3 ? " d" + Math.min(digits, 5) : ""}`;
  }

  function place(el, at) {
    el.style.setProperty("--x", at % play.board.n);
    el.style.setProperty("--y", Math.floor(at / play.board.n));
  }

  function addTile(at, value, kind) {
    const el = document.createElement("div");
    el.className = tileClass(value) + (kind ? " " + kind : "");
    const b = document.createElement("b");
    b.textContent = value;
    el.append(b);
    place(el, at);
    tilesBox.append(el);
    play.tiles.set(at, el);
    return el;
  }

  function setScore(gained) {
    $("score").textContent = play.score;
    if (play.score > play.best) {
      play.best = play.score;
      $("best").textContent = play.best;
    }
    if (gained > 0) {
      const gain = $("gain");
      gain.textContent = "+" + gained;
      gain.classList.remove("show");
      void gain.offsetWidth;
      gain.classList.add("show");
    }
  }

  // ---------- a play ----------

  // A play is dealt as soon as the page opens, and the next one as soon as
  // a play begins, so that on a slow line Play starts at once rather than
  // waiting on the server; a deal that failed is asked for again then.
  let dealing = null;
  function deal() {
    dealing = session ? api({ action: "start", session }) : Promise.reject(new Error("session"));
    dealing.catch(() => {});
    return dealing;
  }

  async function begin() {
    $("play").disabled = true;
    $("again").disabled = true;
    $("introMessage").textContent = "";
    try {
      const dealt = await (dealing || deal()).catch(() => deal());
      dealing = null;
      play = {
        run: dealt.run, rules: dealt.rules, board: new Game2048.Board(dealt.seed, dealt.rules),
        tiles: new Map(), moves: "", times: [], t0: null, last: 0, score: 0, best: storedBest(),
        over: false, kept: false,
      };
      buildCells(play.board.n);
      tilesBox.textContent = "";
      play.board.cells.forEach((v, i) => { if (v) addTile(i, v, "new"); });
      $("won").hidden = true;
      $("best").textContent = play.best;
      setScore(0);
      show("game");
      deal();
    } catch (error) {
      $("introMessage").textContent = problem(error);
      $("resultMessage").textContent = problem(error);
    } finally {
      $("play").disabled = !session;
      $("again").disabled = false;
    }
  }

  function swipe(dir) {
    if (!play || play.over || !$("won").hidden) return;
    const now = performance.now();
    // the server refuses swipes quicker than a hand: drop them here
    if (play.t0 !== null && now - play.last < play.rules.min_gap + 15) return;
    const { gained, moved, slides } = play.board.swipe(dir);
    if (!moved) return;
    if (play.t0 === null) play.t0 = now;
    play.last = now;
    play.moves += dir;
    play.times.push(Math.round(now - play.t0));

    const old = play.tiles;
    play.tiles = new Map();
    const gone = [];
    for (const s of slides) {
      const el = old.get(s.from);
      if (!el) continue;
      el.classList.remove("new", "merged");
      place(el, s.to);
      if (s.merged) {
        gone.push(el, play.tiles.get(s.to) || old.get(s.to));
        play.tiles.delete(s.to);
        addTile(s.to, play.board.cells[s.to], "merged");
      } else {
        play.tiles.set(s.to, el);
      }
    }
    // the merged pair is gone once it has slid into place under the new one
    setTimeout(() => { for (const el of gone) if (el) el.remove(); }, SLIDE_MS + 10);
    const at = play.board.spawn();
    if (at >= 0) addTile(at, play.board.cells[at], "new");

    play.score += gained;
    setScore(gained);
    if (gained >= 128 && navigator.vibrate) navigator.vibrate(12);
    if (!play.kept && play.board.best() >= 2048) {
      play.kept = true;
      setTimeout(() => { $("won").hidden = false; }, SLIDE_MS + 120);
    }
    if (play.board.stuck()) {
      play.over = true;
      setTimeout(() => finish(t.over), 700);
    }
  }

  async function finish(why) {
    if (!play || play.finished) return;
    play.finished = play.over = true;
    if (play.score > storedBest()) storeBest(play.score);
    $("why").textContent = why;
    $("final").textContent = play.score;
    $("tileBest").textContent = t.tile(play.board.best());
    $("resultTable").hidden = true;
    show("result");
    await send(play);
  }

  // send sends a finished play's swipes to be scored, three times over a
  // slow line before it gives up; then the player can send it again, as the
  // play is kept, rather than lose it.
  async function send(done) {
    $("resend").hidden = true;
    $("resultMessage").textContent = t.checking;
    let error = null;
    for (let tries = 0; tries < 3; tries++) {
      try {
        const result = await api({ action: "finish", run: done.run, moves: done.moves, times: done.times });
        $("final").textContent = result.score;
        $("resultMessage").textContent = result.score === 0 ? t.zero : result.improved ? t.best_ : t.notBest(result.score);
        fillTable("resultTable", "resultRows", result.table);
        return;
      } catch (e) {
        error = e;
        // a refusal is final; only a lost connection is worth trying again
        if (e.message === "session" || e.message === "implausible") break;
        await new Promise((r) => setTimeout(r, 1500 * (tries + 1)));
      }
    }
    $("resultMessage").textContent = problem(error);
    $("resend").hidden = error.message === "session" || error.message === "implausible";
  }

  // ---------- the table ----------

  // avatarOf is a player's photo beside their name, or their initial when
  // they have none or hide it.
  function avatarOf(url, name) {
    const initial = document.createElement("span");
    initial.className = "ava";
    initial.textContent = (name || "?").trim().slice(0, 1).toUpperCase() || "?";
    if (!url) return initial;
    const img = new Image();
    img.className = "ava";
    img.alt = "";
    img.decoding = "async";
    img.onerror = () => img.replaceWith(initial);
    img.src = url;
    return img;
  }

  function fillTable(cardId, listId, rows) {
    const list = $(listId);
    list.textContent = "";
    for (const row of rows || []) {
      const item = document.createElement("li");
      if (row.me) item.className = "me";
      for (const [cls, text] of [["pos", row.position], ["name", row.name], ["pts", row.score]]) {
        const span = document.createElement("span");
        span.className = cls;
        if (cls === "name") span.append(avatarOf(row.avatar, row.name));
        span.append(text);
        item.append(span);
      }
      list.append(item);
    }
    $(cardId).hidden = !rows || rows.length === 0;
  }

  async function introTable() {
    if (!session) return;
    try {
      const data = await api({ action: "table", session });
      fillTable("introTable", "introRows", data.table);
    } catch (_) {
      // The table is a nicety; the game is played without it.
    }
  }

  // ---------- input ----------

  const board = $("board");
  let touch = null;
  board.addEventListener("pointerdown", (e) => {
    if (e.target instanceof Element && e.target.closest("button")) return;
    touch = { x: e.clientX, y: e.clientY, id: e.pointerId };
  });
  const release = (e) => {
    if (!touch || e.pointerId !== touch.id) return;
    const dx = e.clientX - touch.x, dy = e.clientY - touch.y;
    touch = null;
    if (Math.max(Math.abs(dx), Math.abs(dy)) < 24) return;
    swipe(Math.abs(dx) > Math.abs(dy) ? (dx > 0 ? "R" : "L") : (dy > 0 ? "D" : "U"));
  };
  board.addEventListener("pointerup", release);
  board.addEventListener("pointercancel", () => { touch = null; });
  // a swipe begun on the board must not scroll or close the page
  board.addEventListener("touchmove", (e) => e.preventDefault(), { passive: false });

  const KEYS = { ArrowLeft: "L", ArrowRight: "R", ArrowUp: "U", ArrowDown: "D", KeyA: "L", KeyD: "R", KeyW: "U", KeyS: "D" };
  addEventListener("keydown", (e) => {
    if ($("game").hidden || !KEYS[e.code]) return;
    e.preventDefault();
    swipe(KEYS[e.code]);
  });

  $("play").addEventListener("click", begin);
  $("again").addEventListener("click", begin);
  $("end").addEventListener("click", () => finish(t.ended));
  $("keep").addEventListener("click", () => { $("won").hidden = true; });
  $("resend").addEventListener("click", () => { if (play) send(play); });
  $("share").addEventListener("click", () => {
    if (window.TelegramGameProxy) TelegramGameProxy.shareScore();
  });

  if (!session) {
    $("play").disabled = true;
    $("introMessage").textContent = t.noSession;
  }
  if (session) deal();
  introTable();
})();

// Telegram's platform, so the device is told apart; the server reads the
// system and model from the User-Agent.
function deviceHeaders() {
  const app = (window.Telegram && window.Telegram.WebApp) || {};
  return { "X-TG-Platform": app.platform || "", "X-TG-Install": installMark() };
}

// installMark is a random mark this Telegram install keeps for the bot's
// apps, made once: the server notes which accounts open the apps in the
// same install, as the owners asked. Empty where storage is off.
function installMark() {
  const key = "tg-install";
  try {
    let mark = localStorage.getItem(key) || "";
    if (!/^[0-9a-f]{32}$/.test(mark)) {
      mark = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");
      localStorage.setItem(key, mark);
    }
    return mark;
  } catch (_) {
    return "";
  }
}
