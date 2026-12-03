// The profile page: the Telegram account that opened it, as /api/me answers
// from the init data Telegram signed — its photo, name, how long it has been
// on Telegram, and a few plain facts, each arriving in turn.
"use strict";

(function () {
  const tg = window.Telegram && window.Telegram.WebApp;
  const $ = (id) => document.getElementById(id);
  const calm = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const texts = {
    uz: {
      title: "Profil", id: "ID", language: "Til", premium: "Premium", phone: "Telefon", system: "Tizim",
      inTelegram: "Telegram'da", since: (d) => `~${d} dan beri`, newbie: "Yangi a'zo",
      years: (n) => `${n} yil`, months: (n) => `${n} oy`,
      yes: "Bor", no: "Yo'q", tapCopy: "Nusxalash uchun bosing", copied: "Nusxalandi",
      people: "Foydalanuvchilar",
      outside: "Bu sahifa Telegram ichida ochiladi. Botga /me yozing.",
      expired: "Sahifa eskirdi. Uni qaytadan oching.", failed: "Hozir ochib bo'lmadi.", retry: "Qayta urinish",
    },
    ru: {
      title: "Профиль", id: "ID", language: "Язык", premium: "Premium", phone: "Телефон", system: "Система",
      inTelegram: "В Telegram", since: (d) => `с ~${d}`, newbie: "Новичок",
      years: (n) => `${n} ${plural(n, "год", "года", "лет")}`,
      months: (n) => `${n} ${plural(n, "месяц", "месяца", "месяцев")}`,
      yes: "Есть", no: "Нет", tapCopy: "Нажмите, чтобы скопировать", copied: "Скопировано",
      people: "Пользователи",
      outside: "Эта страница открывается в Telegram. Напишите боту /me.",
      expired: "Страница устарела. Откройте её заново.", failed: "Сейчас не открылось.", retry: "Повторить",
    },
    en: {
      title: "Profile", id: "ID", language: "Language", premium: "Premium", phone: "Phone", system: "System",
      inTelegram: "On Telegram", since: (d) => `since ~${d}`, newbie: "New member",
      years: (n) => `${n} ${n === 1 ? "year" : "years"}`, months: (n) => `${n} ${n === 1 ? "month" : "months"}`,
      yes: "Yes", no: "No", tapCopy: "Tap to copy", copied: "Copied",
      people: "Users",
      outside: "This page opens inside Telegram. Send /me to the bot.",
      expired: "This page has expired. Open it again.", failed: "Couldn't open right now.", retry: "Try again",
    },
  };
  const user = tg && tg.initDataUnsafe && tg.initDataUnsafe.user;
  const lang = pickLanguage(user && user.language_code);
  const t = texts[lang];
  document.documentElement.lang = lang;

  // Lucide-style line icons; fixed markup, never built from user data.
  const icons = {
    id: '<path d="M4 9h16M4 15h16M10 3 8 21M16 3l-2 18"/>',
    language: '<circle cx="12" cy="12" r="10"/><path d="M2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20"/>',
    phone: '<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>',
    premium: '<path d="M12 2.5l2.9 6 6.6.8-4.9 4.5 1.3 6.5L12 17l-5.9 3.3 1.3-6.5L2.5 9.3l6.6-.8z"/>',
    system: '<rect x="5" y="5" width="14" height="14" rx="2"/><path d="M9 9h6v6H9zM9 1v4M15 1v4M9 19v4M15 19v4M1 9h4M1 15h4M19 9h4M19 15h4"/>',
    people: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/>',
  };

  function start() {
    document.title = t.title;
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
    $("state").hidden = true;
    $("skeleton").hidden = false;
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
    if (me.photo_url) showPhoto(me.photo_url); else loadPhoto(me.id);
    $("ring").classList.toggle("premium", !!me.is_premium);
    $("star").hidden = !me.is_premium;

    const handle = $("handle");
    handle.hidden = !me.username;
    if (me.username) {
      handle.textContent = "@" + me.username;
      handle.onclick = () => copy("@" + me.username);
    }

    renderAge(me.account_date);
    renderTiles(me);

    let i = 0;
    for (const node of [document.querySelector(".hero"), $("age"), ...$("tiles").children]) {
      if (!node || node.hidden) continue;
      node.classList.add("rise");
      node.style.setProperty("--i", i++);
    }
    $("skeleton").hidden = true;
    $("profile").hidden = false;
  }

  // renderAge tells how long the account has been on Telegram, counting up,
  // and slides a dot along Telegram's years to the day it joined.
  function renderAge(stamp) {
    const box = $("age");
    if (!stamp) {
      box.hidden = true;
      return;
    }
    const joined = new Date(stamp + "T00:00:00Z");
    const now = new Date();
    const total = (now.getUTCFullYear() - joined.getUTCFullYear()) * 12 + (now.getUTCMonth() - joined.getUTCMonth())
      - (now.getUTCDate() < joined.getUTCDate() ? 1 : 0);
    $("ageLabel").textContent = t.inTelegram;
    $("ageSince").textContent = t.since(stamp.split("-").reverse().join("."));
    $("ageNow").textContent = String(now.getUTCFullYear());
    box.hidden = false;

    countUp(Math.max(total, 0), (months) => { $("ageValue").textContent = span(months); });

    const first = Date.UTC(2013, 7, 14);
    const share = Math.min(Math.max((joined - first) / (now - first), 0), 1) * 100;
    requestAnimationFrame(() => requestAnimationFrame(() => {
      $("ageFill").style.width = share + "%";
      $("ageDot").style.left = share + "%";
    }));
  }

  function span(months) {
    if (months < 1) return t.newbie;
    const y = Math.floor(months / 12);
    const m = months % 12;
    return [y ? t.years(y) : "", m ? t.months(m) : ""].filter(Boolean).join(" ");
  }

  function countUp(target, draw) {
    if (calm || target === 0) {
      draw(target);
      return;
    }
    const began = performance.now();
    const length = 1200;
    const step = (now) => {
      const p = Math.min((now - began) / length, 1);
      draw(Math.round(target * (1 - Math.pow(1 - p, 3))));
      if (p < 1) requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  }

  function renderTiles(me) {
    const tiles = $("tiles");
    tiles.replaceChildren();
    tiles.append(tile({ icon: "id", key: t.id, value: String(me.id), hint: t.tapCopy, wide: true, onTap: () => copy(String(me.id)) }));
    tiles.append(tile({ icon: "language", key: t.language, value: languageName(me.language) }));
    tiles.append(tile({ icon: "premium", key: t.premium, value: me.is_premium ? t.yes : t.no, gold: !!me.is_premium }));
    const phone = me.model_name || me.model;
    if (phone) tiles.append(tile({ icon: "phone", key: t.phone, value: phone, wide: true }));
    if (me.os) tiles.append(tile({ icon: "system", key: t.system, value: me.os, wide: true }));
    if (me.owner) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "people-link";
      button.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true">${icons.people}</svg>`;
      button.append(document.createTextNode(t.people));
      button.addEventListener("click", () => location.assign("/people/"));
      tiles.append(button);
    }
  }

  function tile({ icon, key, value, hint, wide, gold, onTap }) {
    if (!value) return document.createDocumentFragment();
    const node = document.createElement(onTap ? "button" : "div");
    if (onTap) {
      node.type = "button";
      node.addEventListener("click", onTap);
    }
    node.className = "tile clay" + (wide ? " wide" : "");
    const ico = document.createElement("span");
    ico.className = "ico" + (gold ? " gold" : "");
    ico.setAttribute("aria-hidden", "true");
    ico.innerHTML = `<svg viewBox="0 0 24 24">${icons[icon]}</svg>`;
    const text = document.createElement("div");
    const k = document.createElement("p");
    k.className = "k";
    k.textContent = key;
    const v = document.createElement("p");
    v.className = "v";
    v.textContent = value;
    text.append(k, v);
    if (hint) {
      const h = document.createElement("p");
      h.className = "hint";
      h.textContent = hint;
      text.append(h);
    }
    node.append(ico, text);
    return node;
  }

  function languageName(code) {
    if (!code) return "";
    try {
      const name = new Intl.DisplayNames([lang], { type: "language" }).of(code);
      return name ? name.charAt(0).toUpperCase() + name.slice(1) : code;
    } catch (error) {
      return code;
    }
  }

  async function copy(text) {
    try {
      await navigator.clipboard.writeText(text);
    } catch (error) {
      const area = document.createElement("textarea");
      area.value = text;
      document.body.append(area);
      area.select();
      document.execCommand("copy");
      area.remove();
    }
    if (tg.HapticFeedback) tg.HapticFeedback.notificationOccurred("success");
    const toast = $("toast");
    toast.hidden = true;
    toast.textContent = t.copied;
    void toast.offsetWidth;
    toast.hidden = false;
    clearTimeout(copy.timer);
    copy.timer = setTimeout(() => { toast.hidden = true; }, 1800);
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

// pickLanguage follows the viewer's Telegram language: Uzbek and Russian as
// they are, English for any other language Telegram names, and Uzbek when it
// names none. "ru-RU" and the like count by their first part.
function pickLanguage(code) {
  if (!code) return "uz";
  const base = code.toLowerCase().split("-")[0];
  return base === "uz" || base === "ru" ? base : "en";
}

// plural picks the Russian word form for n: 1 год, 2 года, 5 лет.
function plural(n, one, few, many) {
  const rule = new Intl.PluralRules("ru").select(n);
  return rule === "one" ? one : rule === "few" ? few : many;
}

// Telegram's platform, so the device is told apart; the server reads the
// system and model from the User-Agent.
function deviceHeaders() {
  const app = (window.Telegram && window.Telegram.WebApp) || {};
  return { "X-TG-Platform": app.platform || "" };
}
