// The owners' page of everyone who opened the bot's apps: /api/me answers
// it only for an owner, from the init data Telegram signed; anyone else is
// sent to their own profile. The page speaks the viewer's Telegram language.
"use strict";

(function () {
  const tg = window.Telegram && window.Telegram.WebApp;
  const $ = (id) => document.getElementById(id);
  const view = { query: "", user: "" };
  // page is the list as loaded so far: how many rows, the cursor of the next
  // page ("" when there is none), whether one is on its way, and which load
  // it belongs to, so that a page of an old search is dropped.
  const page = { shown: 0, next: "", busy: false, load: 0 };
  let searchTimer = 0;

  const texts = {
    uz: {
      eyebrowList: "Foydalanuvchilar", all: "Hammasi",
      search: "Ism, @username yoki ID", people: (n) => `${n} kishi`, more: "+",
      linked: (n) => `yana ${n} ta akkaunt (bir odam)`,
      profileTitle: "Telegram profili", linksTitle: "Boshqa akkauntlar (bir odam)",
      devicesTitle: "Qurilmalar", ipsTitle: "IP va tarmoq", locationTitle: "Joylashuv (o'zi ulashgan)",
      noProfile: "Telegram profilini bermadi (botga yozmagan)", kept: "Ilovani ochgandagi ism; Telegram profilini bermadi (botga yozmagan)", unknown: "Ma'lum emas",
      openMap: "🗺 Xaritada ochish", retry: "Qayta urinish",
      expired: "Sahifa eskirdi. Uni qaytadan oching.", failed: "Hozir ochib bo'lmadi.",
      yesterday: "Kecha",
      f: { id: "ID", name: "Ism", username: "Username", bio: "Bio", more: "Ko'proq", less: "Yig'ish", birthday: "Tug'ilgan kun", phone: "Telefon", model: "Model", system: "Tizim",
        platform: "Platforma", seen: "Kirgan", ip: "IP", city: "Shahar",
        region: "Viloyat", country: "Davlat", continent: "Qit'a", coords: "Koordinata", accuracy: "Aniqlik", shared: "Ulashilgan", meters: (n) => `±${n} m`, asn: "ASN", provider: "Provayder" },
    },
    ru: {
      eyebrowList: "Пользователи", all: "Все",
      search: "Имя, @username или ID", people: (n) => `${n} чел.`, more: "+",
      linked: (n) => `ещё ${n} аккаунт (один человек)`,
      profileTitle: "Профиль Telegram", linksTitle: "Другие аккаунты (один человек)",
      devicesTitle: "Устройства", ipsTitle: "IP и сеть", locationTitle: "Местоположение (поделился сам)",
      noProfile: "Профиль Telegram недоступен (не писал боту)", kept: "Имя из приложения; профиль Telegram недоступен (не писал боту)", unknown: "Неизвестно",
      openMap: "🗺 Открыть на карте", retry: "Повторить",
      expired: "Страница устарела. Откройте её заново.", failed: "Сейчас не удалось открыть.",
      yesterday: "Вчера",
      f: { id: "ID", name: "Имя", username: "Username", bio: "Био", more: "Ещё", less: "Свернуть", birthday: "День рождения", phone: "Телефон", model: "Модель", system: "Система",
        platform: "Платформа", seen: "Заходил", ip: "IP", city: "Город",
        region: "Регион", country: "Страна", continent: "Континент", coords: "Координаты", accuracy: "Точность", shared: "Поделился", meters: (n) => `±${n} м`, asn: "ASN", provider: "Провайдер" },
    },
  };

  const user = tg && tg.initDataUnsafe && tg.initDataUnsafe.user;
  const ru = user && user.language_code === "ru";
  const t = ru ? texts.ru : texts.uz;
  const zone = "Asia/Tashkent";
  document.documentElement.lang = ru ? "ru" : "uz";

  function start() {
    if (!tg || !tg.initData) {
      location.replace("/me/");
      return;
    }
    tg.ready();
    tg.expand();
    if (tg.themeParams && Object.keys(tg.themeParams).length > 0) document.documentElement.dataset.tg = "1";
    translate();
    tg.BackButton.onClick(() => {
      view.user = "";
      load();
    });
    $("search").addEventListener("input", () => {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => {
        view.query = $("search").value.trim();
        load();
      }, 300);
    });
    load();
  }

  function translate() {
    document.title = t.eyebrowList;
    $("eyebrow").textContent = t.eyebrowList;
    $("search").placeholder = t.search;
    for (const node of document.querySelectorAll("[data-t]")) node.textContent = t[node.dataset.t];
  }

  // ask posts to /api/me what the owners' page wants, with the init data.
  async function ask(body) {
    const response = await fetch("/api/me", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...deviceHeaders() },
      body: JSON.stringify({ init_data: tg.initData, people: true, ...body }),
    });
    const data = await response.json().catch(() => ({ error: "failed" }));
    return response.ok ? data : { error: data.error || "failed" };
  }

  async function load() {
    document.body.classList.add("loading");
    const current = ++page.load;
    page.busy = false;
    try {
      const data = await ask({ query: view.query, user: view.user });
      if (current !== page.load) return;
      if (data.error) {
        showState(data.error === "expired" ? t.expired : t.failed, data.error !== "expired");
      } else if (!data.owner) {
        location.replace("/me/");
      } else if (data.people) {
        renderList(data.people, data.next || "");
      } else {
        renderPerson(data);
      }
    } catch (error) {
      showState(t.failed, true);
    } finally {
      document.body.classList.remove("loading");
    }
  }

  function renderList(people, next) {
    $("title").textContent = t.all;
    $("eyebrow").textContent = t.eyebrowList;
    document.querySelector(".head").hidden = false;
    tg.BackButton.hide();
    $("state").hidden = true;
    $("detail").hidden = true;
    $("people").replaceChildren();
    page.shown = 0;
    appendPeople(people, next);
    $("list").hidden = false;
  }

  // appendPeople adds a page to the list and says how many are shown, with
  // a plus while more are left to load.
  function appendPeople(people, next) {
    const list = $("people");
    for (const p of people) list.append(personItem(p));
    page.shown += people.length;
    page.next = next;
    $("count").textContent = t.people(page.shown) + (next ? t.more : "");
    $("more").hidden = !next;
  }

  // loadMore fetches the page after the last row, once the end of the list
  // comes near; a failed page is asked for again when it next comes near.
  async function loadMore() {
    if (!page.next || page.busy || view.user) return;
    page.busy = true;
    const current = page.load;
    try {
      const data = await ask({ query: view.query, after: page.next });
      if (current !== page.load) return;
      if (!data.error && data.people) appendPeople(data.people, data.next || "");
    } catch (error) {
      // the sentinel stays, so scrolling asks again
    } finally {
      if (current === page.load) page.busy = false;
    }
    if (current === page.load && page.next && nearEnd) loadMore();
  }

  // The sentinel after the list loads the next page some screens early.
  let nearEnd = false;
  if ("IntersectionObserver" in window) {
    new IntersectionObserver((entries) => {
      nearEnd = entries.some((e) => e.isIntersecting);
      if (nearEnd) loadMore();
    }, { rootMargin: "600px 0px" }).observe($("more"));
  }

  // personItem is one person as a clickable list row that opens them; a
  // badge marks how many other accounts look like the same person.
  function personItem(p) {
    const button = document.createElement("button");
    button.type = "button";
    const text = document.createElement("div");
    text.className = "text";
    const top = document.createElement("div");
    top.className = "top";
    top.append(line("name", p.name || (p.username ? "@" + p.username : p.id)));
    if (p.linked) top.append(linkBadge(p.linked));
    top.append(line("time", when(p.last_seen)));
    text.append(top);
    if (p.name && p.username) text.append(line("sub", "@" + p.username));
    const row = document.createElement("div");
    row.className = "row";
    row.append(face(p.id, p.name, false), text);
    button.append(row);
    button.addEventListener("click", () => {
      view.user = p.id;
      if (tg.HapticFeedback) tg.HapticFeedback.selectionChanged();
      load();
    });
    const item = document.createElement("li");
    item.append(button);
    return item;
  }

  // linkBadge marks how many other accounts look like the same person: a
  // chain and the count, the words read out to a screen reader.
  function linkBadge(count) {
    const badge = document.createElement("span");
    badge.className = "link-badge";
    badge.setAttribute("aria-label", t.linked(count));
    badge.title = t.linked(count);
    badge.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7"/></svg>';
    badge.append(document.createTextNode(String(count + 1)));
    return badge;
  }

  function renderPerson(data) {
    const profile = data.profile || {};
    const name = [profile.first_name, profile.last_name].filter(Boolean).join(" ");
    // The profile card names the person already: no heading above it.
    document.querySelector(".head").hidden = true;
    tg.BackButton.show();
    $("state").hidden = true;
    $("list").hidden = true;

    const facts = $("profile");
    facts.replaceChildren();
    const old = document.querySelector(".face.big");
    if (old) old.remove();
    facts.before(face(data.id, name, true));
    addFact(facts, t.f.id, data.id);
    addFact(facts, t.f.name, name);
    addFact(facts, t.f.username, profile.username ? "@" + profile.username : "");
    addLongFact(facts, t.f.bio, profile.bio);
    addFact(facts, t.f.birthday, birthday(profile.birthday));
    if (!name) addFact(facts, "", t.noProfile);
    else if (profile.kept) addFact(facts, "", t.kept);

    const links = data.links || [];
    const linkList = $("links");
    linkList.replaceChildren();
    for (const p of links) linkList.append(personItem(p));
    $("linksCard").hidden = links.length === 0;

    const devices = $("devices");
    devices.replaceChildren();
    if (data.devices.length === 0) devices.append(line("empty", t.unknown));
    for (const d of data.devices) {
      const item = document.createElement("dl");
      item.className = "facts item";
      addFact(item, t.f.phone, d.name);
      addFact(item, t.f.model, d.model);
      addFact(item, t.f.system, d.os);
      addFact(item, t.f.platform, d.platform);
      // With one phone its time is the address's: shown there alone.
      if (data.devices.length > 1) addFact(item, t.f.seen, span(d.first_seen, d.last_seen));
      devices.append(item);
    }

    const ips = $("ips");
    ips.replaceChildren();
    if (data.ips.length === 0) ips.append(line("empty", t.unknown));
    for (const v of data.ips) {
      const item = document.createElement("div");
      item.className = "item";
      const dl = document.createElement("dl");
      dl.className = "facts";
      addFact(dl, t.f.ip, v.ip);
      addFact(dl, t.f.city, v.city);
      addFact(dl, t.f.region, v.region);
      addFact(dl, t.f.country, [v.country, v.country_code ? `(${v.country_code})` : ""].filter(Boolean).join(" "));
      addFact(dl, t.f.continent, v.continent);
      addFact(dl, t.f.coords, v.map ? `${v.latitude.toFixed(4)}, ${v.longitude.toFixed(4)}` : "");
      addFact(dl, t.f.asn, v.asn ? "AS" + v.asn : "");
      addFact(dl, t.f.provider, v.provider || v.isp);
      addFact(dl, t.f.seen, span(v.first_seen, v.last_seen));
      item.append(dl);
      ips.append(item);
    }
    renderLocation(data.location);
    $("detail").hidden = false;
    window.scrollTo(0, 0);
  }

  // face is a person's profile photo, loaded once it is on screen, over the
  // initial of their name.
  const photos = new Map();
  const watcher = "IntersectionObserver" in window ? new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      watcher.unobserve(entry.target);
      fillFace(entry.target);
    }
  }) : null;

  function face(id, name, big) {
    const node = document.createElement("div");
    node.className = "face" + (big ? " big" : "");
    node.textContent = (name || "?").charAt(0).toUpperCase();
    node.dataset.id = id;
    if (watcher) watcher.observe(node); else fillFace(node);
    return node;
  }

  async function fillFace(node) {
    const id = node.dataset.id;
    if (!photos.has(id)) {
      photos.set(id, fetch("/api/me", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ init_data: tg.initData, photo: id }),
      }).then(async (r) => (r.status === 200 ? URL.createObjectURL(await r.blob()) : "")).catch(() => ""));
    }
    const src = await photos.get(id);
    if (!src) return;
    const img = document.createElement("img");
    img.className = node.className;
    img.alt = "";
    img.src = src;
    node.replaceWith(img);
  }

  function addFact(list, label, value) {
    if (!value) return;
    const dt = document.createElement("dt");
    dt.textContent = label;
    const dd = document.createElement("dd");
    dd.textContent = value;
    list.append(dt, dd);
  }

  // renderLocation shows where the user shared they are, the card hidden
  // when they never did.
  function renderLocation(l) {
    const card = $("locationCard");
    card.hidden = !l;
    if (!l) return;
    const dl = $("location");
    dl.replaceChildren();
    addFact(dl, t.f.city, l.city);
    addFact(dl, t.f.region, l.region);
    addFact(dl, t.f.country, l.country_code);
    addFact(dl, t.f.coords, `${l.latitude.toFixed(5)}, ${l.longitude.toFixed(5)}`);
    addFact(dl, t.f.accuracy, l.accuracy ? t.f.meters(Math.round(l.accuracy)) : "");
    addFact(dl, t.f.shared, when(l.at));
    const old = card.querySelector("button.map");
    if (old) old.remove();
    card.append(mapButton(l.map));
  }

  function mapButton(link) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "map";
    button.textContent = t.openMap;
    button.addEventListener("click", () => tg.openLink(link));
    return button;
  }

  // addLongFact puts a long text, such as a bio, on its own full-width
  // row, cut to three lines with a button to open and close it when it
  // does not fit.
  function addLongFact(list, label, value) {
    if (!value) return;
    const dt = document.createElement("dt");
    dt.textContent = label;
    const dd = document.createElement("dd");
    dd.className = "long";
    const body = document.createElement("div");
    body.className = "long-text";
    body.textContent = value;
    const toggle = document.createElement("button");
    toggle.type = "button";
    toggle.className = "more";
    toggle.hidden = true;
    toggle.textContent = t.f.more;
    toggle.setAttribute("aria-expanded", "false");
    toggle.addEventListener("click", () => {
      const open = dd.classList.toggle("open");
      toggle.textContent = open ? t.f.less : t.f.more;
      toggle.setAttribute("aria-expanded", String(open));
    });
    dd.append(body, toggle);
    list.append(dt, dd);
    // Measured whenever it is laid out: the view may still be hidden now.
    const fits = () => { if (!dd.classList.contains("open")) toggle.hidden = body.scrollHeight <= body.clientHeight + 1; };
    if (window.ResizeObserver) new ResizeObserver(fits).observe(body);
    else requestAnimationFrame(fits);
  }

  function line(className, text) {
    const node = document.createElement(className === "empty" ? "p" : "div");
    node.className = className;
    node.textContent = text;
    return node;
  }

  // when tells last-seen the way a phone does: today, the clock; yesterday,
  // the word; earlier, the date. The day is reckoned in the bot's timezone.
  // span is when something was first and last seen, once when it is the same.
  function span(first, last) {
    const a = when(first), b = when(last);
    return a === b || !a ? b : `${a} – ${b}`;
  }

  function when(stamp) {
    if (!stamp) return "";
    const d = new Date(stamp);
    const now = new Date();
    const on = parts(d);
    const key = (p) => `${p.year}-${p.month}-${p.day}`;
    if (key(on) === key(parts(now))) return `${on.hour}:${on.minute}`;
    if (key(on) === key(parts(new Date(now.getTime() - 86400000)))) return t.yesterday;
    return `${on.day}.${on.month}.${on.year}`;
  }

  // parts is a moment's date and clock in the bot's timezone, two digits
  // each, the same on every Telegram client whatever its locale data.
  function parts(d) {
    const fields = new Intl.DateTimeFormat("en-GB", {
      timeZone: zone, year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23",
    }).formatToParts(d);
    return Object.fromEntries(fields.map((f) => [f.type, f.value]));
  }

  function showState(message, retry) {
    $("list").hidden = true;
    $("detail").hidden = true;
    const state = $("state");
    const p = document.createElement("p");
    p.textContent = message;
    state.replaceChildren(p);
    if (retry) {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = t.retry;
      button.addEventListener("click", load);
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

// birthday is a kept birthday as DD.MM.YYYY, or DD.MM without a year.
function birthday(b) {
  if (!b) return "";
  const pad = (n) => String(n).padStart(2, "0");
  return `${pad(b.day)}.${pad(b.month)}` + (b.year ? `.${b.year}` : "");
}
