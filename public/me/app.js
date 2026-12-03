// The profile page: the Telegram account that opened it and the phone it
// is on, as /api/me answers from the init data Telegram signed.
"use strict";

(function () {
  const tg = window.Telegram && window.Telegram.WebApp;
  const $ = (id) => document.getElementById(id);
  const texts = {
    uz: {
      eyebrow: "Profil", id: "ID", username: "Username", language: "Til", premium: "Telegram Premium",
      phone: "Telefon", system: "Tizim", created: "Telegram'da (taxminan)", yes: "bor", no: "yo'q", people: "👥 Foydalanuvchilar",
      outside: "Bu sahifa Telegram ichida ochiladi. Botga /me yozing.",
      expired: "Sahifa eskirdi. Uni qaytadan oching.", failed: "Hozir ochib bo'lmadi.", retry: "Qayta urinish",
    },
    ru: {
      eyebrow: "Профиль", id: "ID", username: "Username", language: "Язык", premium: "Telegram Premium",
      phone: "Телефон", system: "Система", created: "В Telegram (примерно)", yes: "есть", no: "нет", people: "👥 Пользователи",
      outside: "Эта страница открывается в Telegram. Напишите боту /me.",
      expired: "Страница устарела. Откройте её заново.", failed: "Сейчас не открылось.", retry: "Повторить",
    },
  };
  const user = tg && tg.initDataUnsafe && tg.initDataUnsafe.user;
  const t = texts[user && user.language_code === "ru" ? "ru" : "uz"];

  function start() {
    for (const node of document.querySelectorAll("[data-t]")) node.textContent = t[node.dataset.t];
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
    if (me.photo_url) {
      showPhoto(me.photo_url);
    } else {
      loadPhoto(me.id);
    }
    const facts = $("facts");
    facts.replaceChildren();
    const add = (label, value) => {
      if (!value) return;
      const dt = document.createElement("dt");
      dt.textContent = label;
      const dd = document.createElement("dd");
      dd.textContent = value;
      facts.append(dt, dd);
    };
    add(t.id, String(me.id));
    add(t.username, me.username ? "@" + me.username : "");
    add(t.language, me.language);
    add(t.premium, me.is_premium ? t.yes : t.no);
    add(t.created, me.account_date ? "~" + me.account_date.split("-").reverse().join(".") : "");
    add(t.phone, me.model_name || me.model);
    add(t.system, me.os);
    if (me.owner && !$("people")) {
      const button = document.createElement("button");
      button.type = "button";
      button.id = "people";
      button.className = "people-link";
      button.textContent = t.people;
      button.addEventListener("click", () => location.assign("/people/"));
      $("profile").after(button);
    }
    $("state").hidden = true;
    $("profile").hidden = false;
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
    $("profile").hidden = true;
    if ($("title").textContent === "…") $("title").textContent = t.eyebrow;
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
