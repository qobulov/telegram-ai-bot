// The owners' page of everyone who opened the bot's apps: /api/me answers
// it only for an owner, from the init data Telegram signed; anyone else is
// sent to their own profile.
"use strict";

(function () {
  const tg = window.Telegram && window.Telegram.WebApp;
  const $ = (id) => document.getElementById(id);
  const view = { query: "", user: "" };
  let searchTimer = 0;

  function start() {
    if (!tg || !tg.initData) {
      location.replace("/me/");
      return;
    }
    tg.ready();
    tg.expand();
    if (tg.themeParams && Object.keys(tg.themeParams).length > 0) document.documentElement.dataset.tg = "1";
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

  async function load() {
    document.body.classList.add("loading");
    try {
      const body = { init_data: tg.initData, people: true, query: view.query, user: view.user };
      const response = await fetch("/api/me", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...deviceHeaders() },
        body: JSON.stringify(body),
      });
      const data = await response.json().catch(() => ({ error: "failed" }));
      if (!response.ok || data.error) {
        showState(data.error === "expired" ? "Sahifa eskirdi. Uni qaytadan oching." : "Hozir ochib bo'lmadi.", data.error !== "expired");
      } else if (!data.owner) {
        location.replace("/me/");
      } else if (data.people) {
        renderList(data.people);
      } else {
        renderPerson(data);
      }
    } catch (error) {
      showState("Hozir ochib bo'lmadi.", true);
    } finally {
      document.body.classList.remove("loading");
    }
  }

  function renderList(people) {
    $("title").textContent = "Hammasi";
    $("eyebrow").textContent = "Foydalanuvchilar";
    tg.BackButton.hide();
    $("state").hidden = true;
    $("detail").hidden = true;
    $("count").textContent = `${people.length} kishi` + (people.length >= 200 ? " (oxirgi 200 ta)" : "");
    const list = $("people");
    list.replaceChildren();
    for (const p of people) list.append(personItem(p));
    $("list").hidden = false;
  }

  // personItem is one person as a clickable list row that opens them; a
  // badge marks how many other accounts look like the same person.
  function personItem(p) {
    const button = document.createElement("button");
    button.type = "button";
    const text = document.createElement("div");
    text.className = "text";
    text.append(line("name", [p.name || "—", p.username ? "@" + p.username : "", `· ${p.id}`].filter(Boolean).join(" ")));
    text.append(line("sub", [p.device, p.place].filter(Boolean).join(" · ") || "—"));
    if (p.linked) text.append(line("sub linked", `🔗 yana ${p.linked} ta akkaunt`));
    text.append(line("sub", "Oxirgi: " + when(p.last_seen)));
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

  function renderPerson(data) {
    const profile = data.profile || {};
    const name = [profile.first_name, profile.last_name].filter(Boolean).join(" ");
    $("title").textContent = name || data.id;
    $("eyebrow").textContent = "Foydalanuvchi";
    tg.BackButton.show();
    $("state").hidden = true;
    $("list").hidden = true;

    const facts = $("profile");
    facts.replaceChildren();
    const old = document.querySelector(".face.big");
    if (old) old.remove();
    facts.before(face(data.id, name, true));
    addFact(facts, "ID", data.id);
    addFact(facts, "Ism", name);
    addFact(facts, "Username", profile.username ? "@" + profile.username : "");
    addFact(facts, "Bio", profile.bio);
    if (!name) addFact(facts, "", "Telegram profilini bermadi (botga yozmagan)");

    const links = data.links || [];
    const linkList = $("links");
    linkList.replaceChildren();
    for (const p of links) linkList.append(personItem(p));
    $("linksCard").hidden = links.length === 0;

    const devices = $("devices");
    devices.replaceChildren();
    if (data.devices.length === 0) devices.append(line("empty", "Ma'lum emas"));
    for (const d of data.devices) {
      const item = document.createElement("dl");
      item.className = "facts item";
      addFact(item, "Model", d.model);
      addFact(item, "Tizim", d.os);
      addFact(item, "Platforma", d.platform);
      addFact(item, "Birinchi", when(d.first_seen));
      addFact(item, "Oxirgi", when(d.last_seen));
      devices.append(item);
    }

    const ips = $("ips");
    ips.replaceChildren();
    if (data.ips.length === 0) ips.append(line("empty", "Ma'lum emas"));
    for (const v of data.ips) {
      const item = document.createElement("div");
      item.className = "item";
      const dl = document.createElement("dl");
      dl.className = "facts";
      addFact(dl, "IP", v.ip);
      addFact(dl, "Shahar", v.city);
      addFact(dl, "Viloyat", v.region);
      addFact(dl, "Davlat", [v.country, v.country_code ? `(${v.country_code})` : ""].filter(Boolean).join(" "));
      addFact(dl, "Qit'a", v.continent);
      addFact(dl, "Koordinata", v.map ? `${v.latitude.toFixed(4)}, ${v.longitude.toFixed(4)}` : "");
      addFact(dl, "ASN", v.asn ? "AS" + v.asn : "");
      addFact(dl, "Provayder", v.isp);
      addFact(dl, "Birinchi", when(v.first_seen));
      addFact(dl, "Oxirgi", when(v.last_seen));
      item.append(dl);
      if (v.map) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "map";
        button.textContent = "🗺 Xaritada ochish";
        button.addEventListener("click", () => tg.openLink(v.map));
        item.append(button);
      }
      ips.append(item);
    }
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

  function line(className, text) {
    const node = document.createElement(className === "empty" ? "p" : "div");
    node.className = className;
    node.textContent = text;
    return node;
  }

  function when(stamp) {
    if (!stamp) return "";
    return new Date(stamp).toLocaleString("uz-UZ", { timeZone: "Asia/Tashkent", dateStyle: "short", timeStyle: "short" });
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
      button.textContent = "Qayta urinish";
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
  return { "X-TG-Platform": app.platform || "" };
}
