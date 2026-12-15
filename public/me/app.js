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
      title: "Profil", id: "ID", language: "Til", premium: "Premium", phone: "Qurilma",
      location: "Joylashuv", locate: "Shahrimni aniqlash", locateHint: "Bosing, Telegram ruxsat so'raydi",
      locating: "Aniqlanmoqda…", relocate: "Yangilash uchun bosing", locateDenied: "Ruxsat berilmadi. Bosing va sozlamalarda yoqing",
      locateFailed: "Aniqlab bo'lmadi. Qayta urinib ko'ring",
      birthday: "Tug'ilgan kun", birthdayToday: "Bugun! Tug'ilgan kuningiz bilan!",
      daysLeft: (n) => n === 1 ? "Ertaga" : `${n} kun qoldi`, age: (n) => `${n} yosh`,
      monthNames: ["yanvar", "fevral", "mart", "aprel", "may", "iyun", "iyul", "avgust", "sentabr", "oktabr", "noyabr", "dekabr"],
      date: (d, m, y) => `${d}-${m}` + (y ? `, ${y}` : ""),
      inTelegram: "Telegram'da", since: (d) => `~${d} dan beri`, newbie: "Yangi a'zo",
      years: (n) => `${n} yil`, months: (n) => `${n} oy`,
      yes: "Bor", no: "Yo'q", tapCopy: "Nusxalash uchun bosing", copied: "Nusxalandi",
      people: "Foydalanuvchilar",
      outside: "Bu sahifa Telegram ichida ochiladi. Botga /me yozing.",
      ratings: "Umumiy reyting", ratingsOf: (n) => `Bot taniydigan ${n} kishi orasida`, empty: "Hali ma'lumot yo'q.",
      tabs: { elders: "Oqsoqollar", signs: "Burjlar", gifts: "Sovg'alar" },
      eldersHint: "Eng eski Telegram akkauntlar. Sana ID'dan taxminan hisoblanadi.",
      newest: "Eng yangi akkaunt", signsPeople: (n) => `${n} kishi tug'ilgan kunini ochiq qo'ygan`,
      signsNone: "Hali hech kimning tug'ilgan kuni ochiq emas. Telegram profilida tug'ilgan kunni hammaga ko'rinadigan qilsangiz, shu yerda chiqasiz.",
      giftsHint: "Profildagi sovg'alarning qiymati: oddiysi narxida, noyobi asl narxi va upgrade bilan (bozor narxi emas).", giftsNone: "Hali hech kim profilida sovg'a ko'rsatmagan.",
      gifts: (n) => `${n} sovg'a`, unique: (n) => `${n} noyob`, rarest: "Eng noyob",
      nextBirthday: "Yaqin tug'ilgan kunlar", yourSign: "sizning burjingiz", pending: (n) => `Yana ${n} kishining profili tekshirilmoqda — reyting asta-sekin to'ladi.`,
      ratingsFailed: "Reyting hozir yuklanmadi.", you: "siz",
      signNames: ["Echki", "Qovg'a", "Baliq", "Qo'y", "Buzoq", "Egizaklar", "Qisqichbaqa", "Arslon", "Parizod", "Tarozi", "Chayon", "O'qotar"],
      seasonNames: ["Qish", "Bahor", "Yoz", "Kuz"],
      expired: "Sahifa eskirdi. Uni qaytadan oching.", failed: "Hozir ochib bo'lmadi.", retry: "Qayta urinish",
    },
    ru: {
      title: "Профиль", id: "ID", language: "Язык", premium: "Premium", phone: "Устройство",
      location: "Местоположение", locate: "Определить мой город", locateHint: "Нажмите, Telegram спросит разрешение",
      locating: "Определяем…", relocate: "Нажмите, чтобы обновить", locateDenied: "Доступ не дан. Нажмите и включите в настройках",
      locateFailed: "Не удалось определить. Попробуйте ещё раз",
      birthday: "День рождения", birthdayToday: "Сегодня! С днём рождения!",
      daysLeft: (n) => n === 1 ? "Завтра" : `${plural(n, "остался", "осталось", "осталось")} ${n} ${plural(n, "день", "дня", "дней")}`,
      age: (n) => `${n} ${plural(n, "год", "года", "лет")}`,
      monthNames: ["января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"],
      date: (d, m, y) => `${d} ${m}` + (y ? ` ${y}` : ""),
      inTelegram: "В Telegram", since: (d) => `с ~${d}`, newbie: "Новичок",
      years: (n) => `${n} ${plural(n, "год", "года", "лет")}`,
      months: (n) => `${n} ${plural(n, "месяц", "месяца", "месяцев")}`,
      yes: "Есть", no: "Нет", tapCopy: "Нажмите, чтобы скопировать", copied: "Скопировано",
      people: "Пользователи",
      outside: "Эта страница открывается в Telegram. Напишите боту /me.",
      ratings: "Общий рейтинг", ratingsOf: (n) => `Среди ${n} человек, которых знает бот`, empty: "Пока нет данных.",
      tabs: { elders: "Старейшины", signs: "Знаки", gifts: "Подарки" },
      eldersHint: "Самые старые аккаунты Telegram. Дата примерно вычислена по ID.",
      newest: "Самый новый аккаунт", signsPeople: (n) => `${n} ${plural(n, "человек открыл", "человека открыли", "человек открыли")} день рождения`,
      signsNone: "Пока ни у кого день рождения не открыт. Откройте его в профиле Telegram для всех — и появитесь здесь.",
      giftsHint: "Стоимость подарков в профиле: обычные по цене, уникальные по цене и улучшению (не рыночная цена).", giftsNone: "Пока никто не показывает подарки в профиле.",
      gifts: (n) => `${n} ${plural(n, "подарок", "подарка", "подарков")}`, unique: (n) => `${n} уник.`, rarest: "Самый редкий",
      nextBirthday: "Ближайшие дни рождения", yourSign: "ваш знак", pending: (n) => `Профили ещё ${n} чел. проверяются — рейтинг понемногу наполняется.`,
      ratingsFailed: "Рейтинг сейчас не загрузился.", you: "вы",
      signNames: ["Козерог", "Водолей", "Рыбы", "Овен", "Телец", "Близнецы", "Рак", "Лев", "Дева", "Весы", "Скорпион", "Стрелец"],
      seasonNames: ["Зима", "Весна", "Лето", "Осень"],
      expired: "Страница устарела. Откройте её заново.", failed: "Сейчас не открылось.", retry: "Повторить",
    },
    en: {
      title: "Profile", id: "ID", language: "Language", premium: "Premium", phone: "Device",
      location: "Location", locate: "Find my city", locateHint: "Tap, Telegram will ask for permission",
      locating: "Locating…", relocate: "Tap to update", locateDenied: "Access denied. Tap to allow it in settings",
      locateFailed: "Couldn't find it. Try again",
      birthday: "Birthday", birthdayToday: "Today! Happy birthday!",
      daysLeft: (n) => n === 1 ? "Tomorrow" : `In ${n} days`, age: (n) => `${n} years old`,
      monthNames: ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"],
      date: (d, m, y) => `${m} ${d}` + (y ? `, ${y}` : ""),
      inTelegram: "On Telegram", since: (d) => `since ~${d}`, newbie: "New member",
      years: (n) => `${n} ${n === 1 ? "year" : "years"}`, months: (n) => `${n} ${n === 1 ? "month" : "months"}`,
      yes: "Yes", no: "No", tapCopy: "Tap to copy", copied: "Copied",
      people: "Users",
      outside: "This page opens inside Telegram. Send /me to the bot.",
      ratings: "Overall ratings", ratingsOf: (n) => `Among the ${n} people the bot knows`, empty: "No data yet.",
      tabs: { elders: "Elders", signs: "Signs", gifts: "Gifts" },
      eldersHint: "The oldest Telegram accounts. Dates are estimated from IDs.",
      newest: "Newest account", signsPeople: (n) => `${n} ${n === 1 ? "person shows" : "people show"} their birthday`,
      signsNone: "No one's birthday is public yet. Make yours visible to everyone in your Telegram profile and you will show up here.",
      giftsHint: "Worth of the gifts on profiles: regular at their price, unique at price plus upgrade (not market price).", giftsNone: "No one shows gifts on their profile yet.",
      gifts: (n) => `${n} ${n === 1 ? "gift" : "gifts"}`, unique: (n) => `${n} unique`, rarest: "Rarest",
      nextBirthday: "Coming birthdays", yourSign: "your sign", pending: (n) => `${n} more profiles are being checked; the ratings fill in gradually.`,
      ratingsFailed: "The ratings didn't load right now.", you: "you",
      signNames: ["Capricorn", "Aquarius", "Pisces", "Aries", "Taurus", "Gemini", "Cancer", "Leo", "Virgo", "Libra", "Scorpio", "Sagittarius"],
      seasonNames: ["Winter", "Spring", "Summer", "Autumn"],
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
    location: '<path d="M20 10c0 6-8 12-8 12s-8-6-8-12a8 8 0 0 1 16 0Z"/><circle cx="12" cy="10" r="3"/>',
    birthday: '<path d="M20 21v-8a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8M4 16s.5-1 2-1 2.5 2 4 2 2.5-2 4-2 2.5 2 4 2 2-1 2-1M2 21h20M7 8v3M12 8v3M17 8v3M7 4h.01M12 4h.01M17 4h.01"/>',
    phone: '<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>',
    premium: '<path d="M12 2.5l2.9 6 6.6.8-4.9 4.5 1.3 6.5L12 17l-5.9 3.3 1.3-6.5L2.5 9.3l6.6-.8z"/>',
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
    // The page's colour is the viewer's Telegram colour (their profile's or
    // name's) mixed half and half with the app theme's button colour.
    if (/^#[0-9a-f]{6}$/i.test(me.color || "") && CSS.supports("color", "color-mix(in oklch, red, blue)")) {
      document.documentElement.style.setProperty("--accent",
        `color-mix(in oklch, ${me.color} 50%, var(--tg-theme-button-color, #2f80ed))`);
    }
    if (me.emoji_status) loadEmoji(me.emoji_status);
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

    renderChips(me);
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
    window.dispatchEvent(new Event("me:shown"));
    loadRatings();
  }

  // The group ratings: one of the viewer's groups, ranked by what its
  // members show on their Telegram profiles. The server reads profiles it
  // has not read today, so the answer can take a few seconds.
  const signGlyphs = ["♑", "♒", "♓", "♈", "♉", "♊", "♋", "♌", "♍", "♎", "♏", "♐"];
  let ratingTab = "elders";
  let ratingData = null;

  async function loadRatings() {
    const box = $("ratings");
    box.setAttribute("aria-busy", "true");
    $("ratingsLabel").textContent = t.ratings;
    if (ratingData) $("ratingBody").classList.add("loading");
    else renderRatingSkeleton();
    box.hidden = false;
    try {
      const response = await fetch("/api/me", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...deviceHeaders() },
        body: JSON.stringify({ init_data: tg.initData, ratings: true }),
      });
      const data = await response.json().catch(() => ({ error: "failed" }));
      if (!response.ok || data.error) throw new Error(data.error || "failed");
      ratingData = data;
      renderRatings();
    } catch (error) {
      $("ratingBody").replaceChildren(note(t.ratingsFailed));
    } finally {
      box.removeAttribute("aria-busy");
      $("ratingBody").classList.remove("loading");
    }
  }

  function renderRatingSkeleton() {
    const body = $("ratingBody");
    body.replaceChildren();
    for (let i = 0; i < 4; i++) {
      const row = document.createElement("div");
      row.className = "r-sk";
      body.append(row);
    }
  }

  function renderRatings() {
    const data = ratingData;
    const box = $("ratings");
    $("ratingsOf").textContent = data.people ? t.ratingsOf(data.people) : "";
    const tabs = $("ratingTabs");
    tabs.hidden = false;
    tabs.replaceChildren(...["elders", "signs", "gifts"].map((key) => chip(t.tabs[key], key === ratingTab, () => {
      ratingTab = key;
      renderRatings();
    }, "seg-btn")));
    const body = $("ratingBody");
    body.replaceChildren(...(ratingTab === "elders" ? elderRows(data) : ratingTab === "signs" ? signRows(data.signs) : giftRows(data)));
    const pending = $("ratingNote");
    pending.hidden = !data.pending || ratingTab === "elders";
    pending.textContent = data.pending ? t.pending(data.pending) : "";
    if (!box.classList.contains("rise")) box.classList.add("rise");
  }

  function chip(text, on, onTap, cls) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = cls || "chip";
    b.setAttribute("role", "tab");
    b.setAttribute("aria-selected", on ? "true" : "false");
    b.textContent = text;
    b.addEventListener("click", () => { if (!on) onTap(); });
    return b;
  }

  function note(text) {
    const p = document.createElement("p");
    p.className = "r-empty";
    p.textContent = text;
    return p;
  }

  // rankRow is a place, a name and what it is ranked by; the viewer's own
  // row stands out, and the first three wear gold, silver and bronze.
  function rankRow(place, name, value, me, sub) {
    const row = document.createElement("div");
    row.className = "r-row" + (me ? " me" : "");
    const p = document.createElement("span");
    p.className = "place" + (place <= 3 ? " p" + place : "");
    p.textContent = place;
    const who = document.createElement("div");
    who.className = "who";
    const n = document.createElement("p");
    n.className = "n";
    n.textContent = name + (me ? ` (${t.you})` : "");
    who.append(n);
    if (sub) {
      const s = document.createElement("p");
      s.className = "s";
      s.textContent = sub;
      who.append(s);
    }
    const v = document.createElement("span");
    v.className = "val";
    v.textContent = value;
    row.append(p, who, v);
    return row;
  }

  function hint(text) {
    const p = document.createElement("p");
    p.className = "r-hint";
    p.textContent = text;
    return p;
  }

  function elderRows(data) {
    if (!data.elders.length) return [note(t.empty)];
    const rows = [hint(t.eldersHint)];
    let last = 0;
    for (const e of data.elders) {
      if (e.place > last + 1) rows.push(gap());
      rows.push(rankRow(e.place, e.name, accountAge(e.since), e.me, "~" + monthYear(e.since)));
      last = e.place;
    }
    if (data.newest && !data.elders.some((e) => e.place === data.newest.place)) {
      rows.push(gap(), rankRow(data.newest.place, data.newest.name, accountAge(data.newest.since), data.newest.me, `${t.newest} · ~${monthYear(data.newest.since)}`));
    }
    return rows;
  }

  function gap() {
    const d = document.createElement("div");
    d.className = "r-gap";
    d.setAttribute("aria-hidden", "true");
    d.textContent = "···";
    return d;
  }

  // accountAge is how long an account made in the month since (YYYY-MM)
  // has been on Telegram: "12 yil 8 oy".
  function accountAge(since) {
    const [y, m] = since.split("-").map(Number);
    const now = new Date();
    return span((now.getFullYear() - y) * 12 + (now.getMonth() + 1 - m));
  }

  function monthYear(since) {
    const [y, m] = since.split("-").map(Number);
    if (lang === "uz") return `${y} ${t.monthNames[m - 1]}`;
    return new Date(y, m - 1, 1).toLocaleDateString(lang === "ru" ? "ru-RU" : "en-US", { month: "short", year: "numeric" });
  }

  function signRows(signs) {
    if (!signs.people) return [note(t.signsNone)];
    const rows = [hint(t.signsPeople(signs.people))];
    const top = Math.max(...signs.signs.map((s) => s.count));
    for (const s of signs.signs) {
      const row = document.createElement("div");
      row.className = "r-sign" + (s.me ? " me" : "");
      const glyph = document.createElement("span");
      glyph.className = "glyph";
      glyph.setAttribute("aria-hidden", "true");
      glyph.textContent = signGlyphs[s.sign];
      const who = document.createElement("div");
      who.className = "who";
      const n = document.createElement("p");
      n.className = "n";
      n.textContent = t.signNames[s.sign] + (s.me ? ` · ${t.yourSign}` : "");
      const bar = document.createElement("div");
      bar.className = "bar";
      bar.style.setProperty("--w", `${Math.round((s.count / top) * 100)}%`);
      who.append(n, bar);
      const v = document.createElement("span");
      v.className = "val";
      v.textContent = `${s.count} · ${Math.round((s.count / signs.people) * 100)}%`;
      row.append(glyph, who, v);
      rows.push(row);
    }
    const seasons = document.createElement("div");
    seasons.className = "seasons";
    signs.seasons.forEach((n, i) => {
      const s = document.createElement("div");
      s.className = "season";
      const k = document.createElement("p");
      k.className = "k";
      k.textContent = t.seasonNames[i];
      const v = document.createElement("p");
      v.className = "v";
      v.textContent = n;
      s.append(k, v);
      seasons.append(s);
    });
    rows.push(seasons);
    if (signs.next.length) {
      rows.push(hint(t.nextBirthday));
      for (const b of signs.next) {
        const days = daysUntil(b.day, b.month);
        const when = days === 0 ? t.birthdayToday.split("!")[0] + "!" : t.daysLeft(days);
        const row = rankRow("🎂", b.name, when, false, t.date(b.day, t.monthNames[b.month - 1]));
        row.classList.add("next");
        rows.push(row);
      }
    }
    return rows;
  }

  function giftRows(data) {
    if (!data.gifts.length) return [note(t.giftsNone)];
    const rows = [hint(t.giftsHint)];
    let last = 0;
    for (const g of data.gifts) {
      if (g.place > last + 1) rows.push(gap());
      const parts = [t.gifts(g.count)];
      if (g.unique) parts.push(t.unique(g.unique));
      rows.push(rankRow(g.place, g.name, g.stars ? `~${g.stars.toLocaleString("ru-RU")} ⭐` : "", g.me, parts.join(" · ")));
      last = g.place;
    }
    if (data.rarest) {
      const r = rankRow("💎", data.rarest.name, `${(data.rarest.per_mille / 10).toFixed(1)}%`, false, `${t.rarest} · ${data.rarest.gift}`);
      r.classList.add("next");
      rows.push(r);
    }
    return rows;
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

  // renderChips puts the language and Premium beside the handle, small: they
  // are facts about the viewer, not worth a block each.
  function renderChips(me) {
    const chips = $("chips");
    chips.querySelectorAll(".chip").forEach((chip) => chip.remove());
    const add = (icon, text, gold, label) => {
      if (!text) return;
      const chip = document.createElement("span");
      chip.className = "chip" + (gold ? " gold" : "");
      chip.title = label;
      chip.setAttribute("aria-label", label + ": " + text);
      chip.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true">${icons[icon]}</svg>`;
      chip.append(document.createTextNode(text));
      chips.append(chip);
    };
    add("language", languageName(me.language), false, t.language);
    if (me.is_premium) add("premium", t.premium, true, t.premium);
  }

  function renderTiles(me) {
    const tiles = $("tiles");
    tiles.replaceChildren();
    tiles.append(tile({ icon: "id", key: t.id, value: String(me.id), hint: t.tapCopy, wide: true, onTap: () => copy(String(me.id)) }));
    tiles.append(locationTile(me.place));
    if (me.birthday) tiles.append(birthdayTile(me.birthday));
    const phone = me.model_name || me.model;
    if (phone) tiles.append(tile({ icon: "phone", key: t.phone, value: phone, wide: true }));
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

  // locationTile shows the town and region the viewer shared, or offers to
  // find them; a tap asks the phone where it is, Telegram asking the viewer
  // first, and sends it to be placed and kept.
  function locationTile(place) {
    const where = place ? [place.city, place.region, place.country_code !== "UZ" ? countryName(place.country_code) : ""]
      .filter(Boolean).join(", ") : "";
    const node = tile({
      icon: "location", key: t.location, value: where || t.locate,
      hint: where ? t.relocate : t.locateHint, wide: true, onTap: () => locate(node),
    });
    return node;
  }

  let denied = false;

  async function locate(node) {
    const hint = node.querySelector(".hint");
    if (node.disabled) return;
    const lm = tg.LocationManager;
    if (denied && lm && lm.isInited) {
      lm.openSettings();
      return;
    }
    node.disabled = true;
    hint.textContent = t.locating;
    try {
      const point = await currentPoint();
      if (!point) {
        denied = true;
        hint.textContent = t.locateDenied;
        return;
      }
      const response = await fetch("/api/me", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...deviceHeaders() },
        body: JSON.stringify({ init_data: tg.initData, location: point }),
      });
      const data = await response.json().catch(() => ({}));
      if (!response.ok || data.error) throw new Error(data.error || "failed");
      const me = data.self || data;
      node.replaceWith(locationTile(me.place));
      if (tg.HapticFeedback) tg.HapticFeedback.notificationOccurred("success");
    } catch (error) {
      hint.textContent = t.locateFailed;
    } finally {
      node.disabled = false;
    }
  }

  // currentPoint is where the phone is, null when the viewer refuses:
  // through Telegram's LocationManager where it has one, else the browser.
  function currentPoint() {
    const lm = tg.LocationManager;
    if (lm && tg.isVersionAtLeast && tg.isVersionAtLeast("8.0")) {
      return new Promise((resolve, reject) => {
        const ask = () => {
          if (!lm.isLocationAvailable) return browserPoint().then(resolve, reject);
          lm.getLocation((data) => resolve(data ? {
            latitude: data.latitude, longitude: data.longitude, accuracy: data.horizontal_accuracy || 0,
          } : null));
        };
        if (lm.isInited) ask(); else lm.init(ask);
      });
    }
    return browserPoint();
  }

  function browserPoint() {
    return new Promise((resolve, reject) => {
      if (!navigator.geolocation) return reject(new Error("unavailable"));
      navigator.geolocation.getCurrentPosition(
        (p) => resolve({ latitude: p.coords.latitude, longitude: p.coords.longitude, accuracy: p.coords.accuracy || 0 }),
        (e) => (e.code === 1 ? resolve(null) : reject(e)),
        { enableHighAccuracy: true, timeout: 15000, maximumAge: 60000 },
      );
    });
  }

  function countryName(code) {
    if (!code) return "";
    try {
      return new Intl.DisplayNames([lang], { type: "region" }).of(code) || code;
    } catch (error) {
      return code;
    }
  }

  // birthdayTile shows the day, and how far off it is or that it is today;
  // only when Telegram shows the birthday to the bot.
  function birthdayTile(b) {
    const days = daysUntil(b.day, b.month);
    const hints = [days === 0 ? t.birthdayToday : t.daysLeft(days)];
    if (b.year) hints.push(t.age(ageOn(b, new Date())));
    const node = tile({
      icon: "birthday", key: t.birthday, value: t.date(b.day, t.monthNames[b.month - 1], b.year),
      hint: hints.join(" · "), wide: true, gold: days === 0,
    });
    if (days === 0) node.classList.add("today");
    return node;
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

  // loadEmoji puts the viewer's emoji status beside their name: a video
  // one plays, still ones are a picture. Nothing shows when it fails.
  async function loadEmoji(id) {
    try {
      const response = await fetch("/api/me", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ init_data: tg.initData, emoji: String(id) }),
      });
      if (response.status !== 200) return;
      const blob = await response.blob();
      if (!/^(image|video)\//.test(blob.type)) return;
      const url = URL.createObjectURL(blob);
      let node;
      if (blob.type.startsWith("video/")) {
        node = document.createElement("video");
        Object.assign(node, { src: url, muted: true, loop: !calm, autoplay: !calm, playsInline: true });
      } else {
        node = document.createElement("img");
        node.src = url;
        node.alt = "";
      }
      node.className = "estatus";
      node.setAttribute("aria-hidden", "true");
      $("title").append(node);
    } catch (error) {
      // The name stands alone.
    }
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

// daysUntil is how many days from today, the viewer's own, to the next
// day/month; 0 is today. 29 February counts as the 28th in other years.
function daysUntil(day, month) {
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const on = (year) => {
    const leap = (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;
    return new Date(year, month - 1, month === 2 && day === 29 && !leap ? 28 : day);
  };
  let next = on(today.getFullYear());
  if (next < today) next = on(today.getFullYear() + 1);
  return Math.round((next - today) / 86400000);
}

// ageOn is how old someone born on b is on date.
function ageOn(b, date) {
  let age = date.getFullYear() - b.year;
  if (date.getMonth() + 1 < b.month || (date.getMonth() + 1 === b.month && date.getDate() < b.day)) age--;
  return age;
}
