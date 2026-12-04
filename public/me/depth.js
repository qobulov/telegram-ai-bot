// Depth on the profile page: the hero and the info blocks lean toward a
// finger or, on a spring, toward the ground as the phone is turned; the
// backdrop slides a little the other way; the season's weather falls down
// the screen. All of it is only looks: the page works the same without it.
(() => {
  "use strict";
  const tg = window.Telegram && window.Telegram.WebApp;
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
  // The blocks that lean: the profile card and the info under it, not the
  // ratings, which are read line by line. Each leans at most its own
  // number of degrees: the big card more, the small tiles less.
  const TILTED = [[".card3d", 12], ["#age", 6], ["#tiles > .tile", 7]];

  // gravity is where the ground pulls every block, from -1 to 1 on each
  // axis; a finger on a block pulls that block alone. Each block follows its
  // pull on a spring, so it overshoots a little and settles, as a thing with
  // weight would. level is how far the phone is turned about the screen's
  // own axis, from how it was first held: the weather falls down by it.
  const gravity = { x: 0, y: 0 };
  const motion = { level: 0 };
  const backdrop = document.querySelector(".backdrop");
  const STIFF = 90, DAMP = 9; // the spring: how hard it pulls, how soon it stops
  const springs = new WeakMap();

  function springOf(el) {
    let s = springs.get(el);
    if (!s) springs.set(el, (s = { x: 0, y: 0, vx: 0, vy: 0, finger: null }));
    return s;
  }

  function tilted() {
    const out = [];
    for (const [selector, max] of TILTED) {
      for (const el of document.querySelectorAll(selector)) if (!el.hidden) out.push([el, max]);
    }
    return out;
  }

  // ---- the blocks ----------------------------------------------------------

  let frame = 0, last = 0;
  function wake() {
    if (!frame) { last = performance.now(); frame = requestAnimationFrame(step); }
  }

  function step(now) {
    frame = 0;
    const dt = Math.min(0.05, (now - last) / 1000);
    last = now;
    let moving = false;
    for (const [el, max] of tilted()) {
      const s = springOf(el), pull = s.finger || gravity;
      s.vx += ((pull.x - s.x) * STIFF - s.vx * DAMP) * dt;
      s.vy += ((pull.y - s.y) * STIFF - s.vy * DAMP) * dt;
      s.x += s.vx * dt;
      s.y += s.vy * dt;
      if (Math.abs(pull.x - s.x) + Math.abs(pull.y - s.y) + Math.abs(s.vx) + Math.abs(s.vy) > 0.01) moving = true;
      el.style.setProperty("--rx", (-s.y * max).toFixed(2) + "deg");
      el.style.setProperty("--ry", (s.x * max).toFixed(2) + "deg");
      el.style.setProperty("--mx", (50 + s.x * 40).toFixed(1) + "%");
      el.style.setProperty("--my", (50 + s.y * 40).toFixed(1) + "%");
      // ...and sink a few pixels toward the ground, as if they had weight.
      el.style.setProperty("--dx", (s.x * max * 0.5).toFixed(1) + "px");
      el.style.setProperty("--dy", (s.y * max * 0.5).toFixed(1) + "px");
      // The backdrop slides the other way, a little: it is far behind.
      if (el.classList.contains("card3d") && backdrop) {
        backdrop.style.setProperty("--px", (-s.x * 18).toFixed(1) + "px");
        backdrop.style.setProperty("--py", (-s.y * 18).toFixed(1) + "px");
      }
    }
    if (moving) wake();
  }

  // A finger on a block leans it toward the finger; let go, gravity has it
  // again. The listeners sit on the page, so tiles drawn again later lean too.
  function followFingers(root) {
    const blockOf = (e) => {
      for (const [selector] of TILTED) {
        const el = e.target.closest && e.target.closest(selector);
        if (el) return el;
      }
      return null;
    };
    const press = (e) => {
      const el = blockOf(e);
      if (!el) return;
      const r = el.getBoundingClientRect();
      const x = Math.max(-1, Math.min(1, ((e.clientX - r.left) / r.width) * 2 - 1));
      const y = Math.max(-1, Math.min(1, ((e.clientY - r.top) / r.height) * 2 - 1));
      springOf(el).finger = { x, y };
      wake();
    };
    root.addEventListener("pointerdown", press);
    root.addEventListener("pointermove", (e) => { if (e.pointerType === "mouse" || e.buttons) press(e); });
    const release = (e) => {
      for (const [el] of tilted()) {
        if (e.type === "pointerout" && el.contains(e.relatedTarget)) continue;
        springOf(el).finger = null;
      }
      wake();
    };
    for (const type of ["pointerup", "pointercancel", "pointerout"]) root.addEventListener(type, release);
  }

  function tiltBlocks() {
    followFingers(document.getElementById("profile") || document.body);
    followGravity((x, y) => {
      x = Math.max(-1, Math.min(1, x));
      y = Math.max(-1, Math.min(1, y));
      // A hand is never still: a change too small to see wakes nothing, so a
      // phone held still lets the page rest instead of drawing all the time.
      if (Math.abs(x - gravity.x) + Math.abs(y - gravity.y) < 0.02) return;
      gravity.x = x;
      gravity.y = y;
      wake();
    });
  }

  // followGravity pulls the card toward the ground as the phone is turned
  // from how it was first held, from Telegram's accelerometer (Bot API 8.0),
  // which asks the viewer nothing. Its readings hold gravity and every
  // shake; a slow average keeps gravity alone.
  function followGravity(pull) {
    const sensor = tg && tg.Accelerometer;
    if (still || !sensor || !tg.isVersionAtLeast || !tg.isVersionAtLeast("8.0")) return;
    const SMOOTH = 0.12; // how much of each reading the average takes
    const FULL = 4; // m/s² of sideways gravity that is a full lean (about 25°)
    let g = null, rest = null, readings = 0;
    tg.onEvent("accelerometerChanged", () => {
      const { x, y, z } = sensor;
      if (x == null || y == null || z == null) return;
      g = g ? { x: g.x + (x - g.x) * SMOOTH, y: g.y + (y - g.y) * SMOOTH, z: g.z + (z - g.z) * SMOOTH } : { x, y, z };
      // How the phone was held once the average settles is upright for it.
      if (!rest) {
        if (++readings < 15) return;
        rest = { ...g, roll: Math.atan2(g.x, Math.hypot(g.y, g.z)) };
      }
      pull(-(g.x - rest.x) / FULL, (g.y - rest.y) / FULL);
      motion.level = Math.atan2(g.x, Math.hypot(g.y, g.z)) - rest.roll;
    });
    const begin = () => { g = null; rest = null; readings = 0; sensor.start({ refresh_rate: 40 }); };
    begin();
    document.addEventListener("visibilitychange", () => (document.hidden ? sensor.stop() : begin()));
  }

  // ---- colours -------------------------------------------------------------

  // rgbOf is a CSS colour as numbers from 0 to 1, read through a canvas,
  // which takes oklch and color-mix as the page writes them.
  function rgbOf(css) {
    const c = document.createElement("canvas");
    c.width = c.height = 1;
    const ctx = c.getContext("2d");
    ctx.fillStyle = "#000";
    ctx.fillStyle = css;
    ctx.fillRect(0, 0, 1, 1);
    const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data;
    return [r / 255, g / 255, b / 255];
  }

  function resolved(variable) {
    const probe = document.createElement("i");
    probe.style.color = `var(${variable})`;
    probe.hidden = true;
    document.body.appendChild(probe);
    const color = getComputedStyle(probe).color;
    probe.remove();
    return rgbOf(color);
  }

  // ---- the weather ---------------------------------------------------------

  // seasonOf is the season of a date in the north: snow in winter, rain in
  // spring, fireflies in summer, leaves in autumn. ?season= picks one, for
  // looking at each.
  function seasonOf(date) {
    const asked = new URLSearchParams(location.search).get("season");
    if (["winter", "spring", "summer", "autumn"].includes(asked)) return asked;
    const m = date.getMonth();
    return m === 11 || m < 2 ? "winter" : m < 5 ? "spring" : m < 8 ? "summer" : "autumn";
  }

  // The backdrop's third colour: frost, new grass, sun, fallen leaves.
  const SEASON_TINT = { winter: "#b49cff", spring: "#6fd49a", summer: "#ffc24f", autumn: "#ff8547" };

  const LEAVES = ["#e8742c", "#d9472b", "#f2b233", "#b5652a", "#c98a2e"];

  // Each kind of weather: how many, and how one is born, moves and is drawn.
  // fall is the way down on the screen, a unit vector; fireflies ignore it.
  const WEATHER = {
    winter: {
      count: 70,
      born: (w, h, top) => ({ x: Math.random() * w, y: top ? -10 : Math.random() * h, r: 1.2 + Math.random() * 2.2, v: 28 + Math.random() * 40, phase: Math.random() * 6.3 }),
      move(p, dt, t, fall) {
        const sway = Math.sin(t * 1.3 + p.phase) * 18;
        p.x += (fall.x * p.v + fall.y * sway) * dt;
        p.y += (fall.y * p.v - fall.x * sway) * dt;
      },
      draw(ctx, p, dark) {
        ctx.fillStyle = dark ? "rgba(255,255,255,.85)" : "rgba(150,175,210,.75)";
        ctx.beginPath(); ctx.arc(p.x, p.y, p.r, 0, 6.283); ctx.fill();
      },
    },
    spring: {
      count: 55,
      born: (w, h, top) => ({ x: Math.random() * w * 1.2 - w * 0.1, y: top ? -20 : Math.random() * h, len: 10 + Math.random() * 10, v: 520 + Math.random() * 220 }),
      move(p, dt, t, fall) { p.x += fall.x * p.v * dt; p.y += fall.y * p.v * dt; p.fall = fall; },
      draw(ctx, p, dark) {
        const f = p.fall || { x: 0, y: 1 };
        ctx.strokeStyle = dark ? "rgba(170,200,255,.38)" : "rgba(70,110,170,.32)";
        ctx.lineWidth = 1.2;
        ctx.beginPath(); ctx.moveTo(p.x, p.y); ctx.lineTo(p.x - f.x * p.len, p.y - f.y * p.len); ctx.stroke();
      },
    },
    summer: {
      count: 22,
      born: (w, h) => ({ x: Math.random() * w, y: Math.random() * h, a: Math.random() * 6.3, v: 12 + Math.random() * 16, phase: Math.random() * 6.3 }),
      move(p, dt, t) {
        p.a += (Math.random() - 0.5) * 2 * dt;
        p.x += Math.cos(p.a) * p.v * dt;
        p.y += Math.sin(p.a) * p.v * dt;
        p.glow = 0.5 + 0.5 * Math.sin(t * 2 + p.phase);
      },
      draw(ctx, p, dark) {
        const g = ctx.createRadialGradient(p.x, p.y, 0, p.x, p.y, 7);
        const c = dark ? "222,255,140" : "190,150,20";
        g.addColorStop(0, `rgba(${c},${(0.9 * p.glow).toFixed(2)})`);
        g.addColorStop(1, `rgba(${c},0)`);
        ctx.fillStyle = g;
        ctx.fillRect(p.x - 7, p.y - 7, 14, 14);
      },
    },
    autumn: {
      count: 14,
      born: (w, h, top) => ({ x: Math.random() * w, y: top ? -20 : Math.random() * h, size: 7 + Math.random() * 7, v: 35 + Math.random() * 30, spin: Math.random() * 6.3, turn: (Math.random() - 0.5) * 3, phase: Math.random() * 6.3, color: LEAVES[(Math.random() * LEAVES.length) | 0] }),
      move(p, dt, t, fall) {
        const sway = Math.sin(t * 0.9 + p.phase) * 40;
        p.x += (fall.x * p.v + fall.y * sway) * dt;
        p.y += (fall.y * p.v - fall.x * sway) * dt;
        p.spin += p.turn * dt;
        p.flip = Math.cos(t * 1.7 + p.phase); // a leaf turning over shows its edge
      },
      draw(ctx, p) {
        ctx.save();
        ctx.translate(p.x, p.y);
        ctx.rotate(p.spin);
        ctx.scale(1, Math.max(0.15, Math.abs(p.flip)));
        ctx.fillStyle = p.color;
        ctx.globalAlpha = 0.85;
        ctx.beginPath();
        ctx.moveTo(-p.size, 0);
        ctx.quadraticCurveTo(0, -p.size * 0.6, p.size, 0);
        ctx.quadraticCurveTo(0, p.size * 0.6, -p.size, 0);
        ctx.fill();
        ctx.strokeStyle = "rgba(0,0,0,.18)";
        ctx.lineWidth = 0.8;
        ctx.beginPath(); ctx.moveTo(-p.size, 0); ctx.lineTo(p.size, 0); ctx.stroke();
        ctx.restore();
      },
    },
  };

  // startWeather lets the season's weather fall over the page, toward the
  // real ground as the phone is turned, light enough to read through. It
  // needs no WebGL: a flat canvas draws it.
  function startWeather() {
    const kind = WEATHER[seasonOf(new Date())];
    const canvas = document.createElement("canvas");
    canvas.className = "weather";
    canvas.setAttribute("aria-hidden", "true");
    document.body.appendChild(canvas);
    const ctx = canvas.getContext("2d");
    const bg = resolved("--bg");
    const dark = 0.2126 * bg[0] + 0.7152 * bg[1] + 0.0722 * bg[2] < 0.5;
    let w = 0, h = 0;
    const size = () => {
      // Soft dots need no sharp pixels: one canvas pixel to a CSS pixel
      // draws a quarter of what a 2x screen would ask.
      const ratio = 1;
      w = innerWidth; h = innerHeight;
      canvas.width = w * ratio; canvas.height = h * ratio;
      ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    };
    size();
    window.addEventListener("resize", size);
    const count = innerWidth < 500 ? Math.round(kind.count * 0.7) : kind.count;
    const parts = Array.from({ length: count }, () => kind.born(w, h, false));

    const FRAME = 1000 / 30;
    let last = performance.now(), running = true;
    const draw = (now) => {
      if (running) requestAnimationFrame(draw);
      if (now - last < FRAME - 2) return;
      const dt = Math.min(0.1, (now - last) / 1000);
      last = now;
      const fall = { x: Math.sin(motion.level), y: Math.cos(motion.level) };
      ctx.clearRect(0, 0, w, h);
      for (let i = 0; i < parts.length; i++) {
        const p = parts[i];
        kind.move(p, dt, now / 1000, fall);
        // Gone off any edge, it is born again at the top, where it falls from.
        if (p.x < -40 || p.x > w + 40 || p.y < -40 || p.y > h + 40) {
          const fresh = kind.born(w, h, true);
          if (kind === WEATHER.summer) Object.assign(p, fresh);
          else {
            // The top is the side the fall comes from: the far edge of -fall.
            Object.assign(p, fresh);
            const along = Math.random() * (Math.abs(fall.y) * w + Math.abs(fall.x) * h);
            if (Math.abs(fall.y) * w > along) { p.x = Math.random() * w; p.y = fall.y > 0 ? -20 : h + 20; }
            else { p.y = Math.random() * h; p.x = fall.x > 0 ? -20 : w + 20; }
          }
        }
        kind.draw(ctx, p, dark);
      }
    };
    document.addEventListener("visibilitychange", () => {
      running = !document.hidden;
      if (running) { last = performance.now(); requestAnimationFrame(draw); }
    });
    requestAnimationFrame(draw);
    requestAnimationFrame(() => canvas.classList.add("on"));
  }

  // ---- start ---------------------------------------------------------------

  let started = false;
  function start() {
    if (started) return;
    started = true;
    document.documentElement.style.setProperty("--season", SEASON_TINT[seasonOf(new Date())]);
    if (!still) { tiltBlocks(); startWeather(); }
  }
  window.addEventListener("me:shown", start);
})();
