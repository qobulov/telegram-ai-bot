// The profile page: the Telegram account that opened it, as an animated
// card, and the phone it is on, as /api/me answers from the init data
// Telegram signed.
"use strict";

(function () {
  const tg = window.Telegram && window.Telegram.WebApp;
  const $ = (id) => document.getElementById(id);
  const calm = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const texts = {
    uz: {
      eyebrow: "Profil", id: "ID", username: "Username", language: "Til", premium: "Telegram Premium",
      phone: "Telefon", system: "Tizim", created: "Telegram'da", yes: "bor", no: "yo'q", people: "👥 Foydalanuvchilar",
      outside: "Bu sahifa Telegram ichida ochiladi. Botga /me yozing.",
      expired: "Sahifa eskirdi. Uni qaytadan oching.", failed: "Hozir ochib bo'lmadi.", retry: "Qayta urinish",
      owner: "Ega", copied: "Nusxalandi",
    },
    ru: {
      eyebrow: "Профиль", id: "ID", username: "Username", language: "Язык", premium: "Telegram Premium",
      phone: "Телефон", system: "Система", created: "В Telegram", yes: "есть", no: "нет", people: "👥 Пользователи",
      outside: "Эта страница открывается в Telegram. Напишите боту /me.",
      expired: "Страница устарела. Откройте её заново.", failed: "Сейчас не открылось.", retry: "Повторить",
      owner: "Владелец", copied: "Скопировано",
    },
  };
  const user = tg && tg.initDataUnsafe && tg.initDataUnsafe.user;
  const t = texts[user && user.language_code === "ru" ? "ru" : "uz"];

  function start() {
    document.addEventListener("visibilitychange", () => document.body.classList.toggle("asleep", document.hidden));
    if (!tg || !tg.initData) {
      showState(t.outside);
      return;
    }
    tg.ready();
    tg.expand();
    if (tg.themeParams && Object.keys(tg.themeParams).length > 0) document.documentElement.dataset.tg = "1";
    load();
  }

  async function load() {
    $("skeleton").hidden = false;
    $("state").hidden = true;
    try {
      const response = await fetch("/api/me", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...deviceHeaders() },
        body: JSON.stringify({ init_data: tg.initData }),
      });
      const data = await response.json().catch(() => ({ error: "failed" }));
      if (!response.ok || data.error) {
        showState(data.error === "expired" ? t.expired : t.failed, data.error === "expired" ? null : load);
        return;
      }
      render(data.self || data);
    } catch (error) {
      showState(t.failed, load);
    }
  }

  function render(me) {
    const name = [me.first_name, me.last_name].filter(Boolean).join(" ");
    $("title").textContent = name || String(me.id);
    $("initial").textContent = (name || "?").charAt(0).toUpperCase();
    if (me.username) {
      $("handle").textContent = "@" + me.username;
      $("handle").hidden = false;
    }
    if (me.photo_url) {
      showPhoto(me.photo_url);
    } else {
      loadPhoto(me.id);
    }
    // A Premium account gets a gold card.
    document.documentElement.classList.toggle("premium", Boolean(me.is_premium));
    renderBadges(me);
    renderFacts(me);
    if (me.owner && !$("people")) {
      const button = document.createElement("button");
      button.type = "button";
      button.id = "people";
      button.className = "people-link";
      button.textContent = t.people;
      button.addEventListener("click", () => location.assign("/people/"));
      $("profile").after(button);
    }
    $("skeleton").hidden = true;
    $("state").hidden = true;
    $("profile").hidden = false;
    document.querySelectorAll("#profile .rise").forEach((node, i) => node.style.setProperty("--i", i));
    tilt($("profile"));
  }

  function renderBadges(me) {
    const badges = $("badges");
    badges.replaceChildren();
    const badge = (text, gold) => {
      const span = document.createElement("span");
      span.className = "badge" + (gold ? " gold" : "");
      span.textContent = text;
      badges.append(span);
    };
    if (me.is_premium) badge("★ Premium", true);
    if (me.owner) badge(t.owner, false);
  }

  function renderFacts(me) {
    const facts = $("facts");
    facts.replaceChildren();
    const add = (label, value, opts) => {
      if (!value) return;
      const tile = document.createElement("div");
      tile.className = "fact rise" + (opts && opts.wide ? " wide" : "");
      const dt = document.createElement("dt");
      dt.textContent = label;
      const dd = document.createElement("dd");
      dd.textContent = value;
      tile.append(dt, dd);
      if (opts && opts.copy) makeCopy(tile, value);
      facts.append(tile);
    };
    add(t.id, String(me.id), { copy: true });
    add(t.language, me.language);
    add(t.username, me.username ? "@" + me.username : "", { wide: true, copy: true });
    add(t.premium, me.is_premium ? t.yes : t.no);
    add(t.created, me.account_date ? "~" + me.account_date.split("-").reverse().join(".") : "");
    add(t.phone, me.model_name || me.model);
    add(t.system, me.os);
  }

  // makeCopy copies the tile's value on a tap, as a button for the keyboard.
  function makeCopy(tile, value) {
    tile.classList.add("copy");
    tile.tabIndex = 0;
    tile.setAttribute("role", "button");
    const copy = async () => {
      try {
        await navigator.clipboard.writeText(value);
        haptic("light");
        toast(t.copied);
      } catch (_) {
        // Some phones refuse the clipboard; the value is still there to read.
      }
    };
    tile.addEventListener("click", copy);
    tile.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        copy();
      }
    });
  }

  let toastTimer = 0;
  function toast(message) {
    const box = $("toast");
    box.textContent = message;
    box.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { box.hidden = true; }, 1600);
  }

  // tilt leans the card toward the finger, once a frame at most, and back
  // when it lets go.
  function tilt(card) {
    if (calm || card.dataset.tilt) return;
    card.dataset.tilt = "1";
    let frame = 0;
    let x = 0;
    let y = 0;
    const lean = () => {
      frame = 0;
      card.style.setProperty("--ry", `${(x - 0.5) * 10}deg`);
      card.style.setProperty("--rx", `${(0.5 - y) * 8}deg`);
    };
    card.addEventListener("pointermove", (event) => {
      const box = card.getBoundingClientRect();
      x = (event.clientX - box.left) / box.width;
      y = (event.clientY - box.top) / box.height;
      card.classList.add("tilting");
      if (!frame) frame = requestAnimationFrame(lean);
    });
    const settle = () => {
      card.classList.remove("tilting");
      card.style.setProperty("--rx", "0deg");
      card.style.setProperty("--ry", "0deg");
    };
    card.addEventListener("pointerleave", settle);
    card.addEventListener("pointerup", settle);
    card.addEventListener("pointercancel", settle);
  }

  function haptic(style) {
    try {
      if (tg && tg.HapticFeedback) tg.HapticFeedback.impactOccurred(style);
    } catch (_) {
      // An old Telegram has no haptics.
    }
  }

  function showPhoto(src) {
    $("photo").onload = () => {
      $("photo").hidden = false;
      $("initial").hidden = true;
    };
    $("photo").src = src;
  }

  async function loadPhoto(id) {
    try {
      const response = await fetch("/api/me", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ init_data: tg.initData, photo: String(id) }),
      });
      if (response.status === 200) showPhoto(URL.createObjectURL(await response.blob()));
    } catch (error) {
      // The initial stays.
    }
  }

  function showState(message, retry) {
    $("skeleton").hidden = true;
    $("profile").hidden = true;
    const state = $("state");
    const p = document.createElement("p");
    p.textContent = message;
    state.replaceChildren(p);
    if (retry) {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = t.retry;
      button.addEventListener("click", retry);
      state.append(button);
    }
    state.hidden = false;
  }

  start();
})();

// Telegram's platform, so the device is told apart; the server reads the
// system and model from the User-Agent.
function deviceHeaders() {
  const app = (window.Telegram && window.Telegram.WebApp) || {};
  return { "X-TG-Platform": app.platform || "" };
}
