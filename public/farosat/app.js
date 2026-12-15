// The Farosat shop: a member's farosat in a group, and the packs of grams
// they can buy with Stars. One pack is picked at a time; the gold button at
// the bottom pays for it.
(function () {
  "use strict";
  const tg = window.Telegram && window.Telegram.WebApp;
  if (tg) {
    tg.ready();
    tg.expand();
    if (tg.themeParams && Object.keys(tg.themeParams).length > 0) document.documentElement.dataset.tg = "1";
  }
  const params = new URLSearchParams(location.search);
  const group = params.get("g") || (tg && tg.initDataUnsafe && tg.initDataUnsafe.start_param) || "";
  const $ = (id) => document.getElementById(id);
  const fmt = (n) => String(n).replace(/\B(?=(\d{3})+(?!\d))/g, " ");

  // Each pack's hue, smallest first: they warm as the packs grow.
  const HUES = ["#3aa0ff", "#22b8cf", "#20c997", "#51cf66", "#9775fa", "#e64980", "#fd7e14", "#f5b400"];
  const GEM = `<svg class="gem" viewBox="0 0 32 32" aria-hidden="true"><path class="body" d="M9 4h14l7 8-14 17L2 12z"/><path class="shine" d="M9 4h7l-5 8H2zM16 4h7l-3 8h-9z" opacity=".5"/></svg>`;
  const TICK = `<span class="tick" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg></span>`;

  let data = null;
  let picked = 0;

  async function api(action, extra) {
    const res = await fetch("/api/farosat", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...deviceHeaders() },
      body: JSON.stringify({ init_data: (tg && tg.initData) || "", group, action, ...extra }),
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(body.error || "unavailable");
    return body;
  }

  const errors = {
    no_group: "Do'konni guruhdagi «🧠 Farosat do'koni» tugmasi orqali oching.",
    stale: "Sahifa eskirdi: ilovani yopib, qayta oching.",
    forged: "Do'konni Telegram ichida oching.",
  };

  function showError(code) {
    $("state").textContent = errors[code] || "Hozir ochib bo'lmadi, birozdan keyin urinib ko'ring.";
    $("state").hidden = false;
    $("page").hidden = true;
    $("paybar").hidden = true;
  }

  async function load(first) {
    try {
      data = await api("state");
    } catch (e) {
      if (first) showError(e.message);
      return;
    }
    $("state").hidden = true;
    $("page").hidden = false;
    $("paybar").hidden = false;
    showBalance();
    if (first) {
      const asked = Number(params.get("pack"));
      // Without a pack asked for, the middle one: big enough to matter, small
      // enough to try.
      pick(params.has("pack") && Number.isInteger(asked) ? asked : Math.floor((data.packs.length - 1) / 2), true);
    } else {
      showAfter();
    }
  }

  function showBalance() {
    $("grams").textContent = fmt(data.grams);
    const place = $("place");
    place.hidden = !(data.place > 0);
    place.textContent = `🏆 Guruhda ${data.place}-o'rin`;
  }

  function renderPacks() {
    const box = $("packs");
    box.textContent = "";
    data.packs.forEach((p, i) => {
      const card = document.createElement("button");
      card.type = "button";
      card.className = "pack";
      card.setAttribute("role", "radio");
      card.style.setProperty("--hue", HUES[i % HUES.length]);
      card.innerHTML = `${GEM}${TICK}<span class="name"></span><span class="amount">+<b></b> <small>gram</small></span><span class="price"></span>`;
      card.querySelector(".name").textContent = p.name;
      card.querySelector(".amount b").textContent = fmt(p.stars);
      card.querySelector(".price").textContent = `⭐ ${fmt(p.stars)}`;
      card.setAttribute("aria-label", `${p.name}: ${fmt(p.stars)} gram, ${fmt(p.stars)} Stars`);
      card.addEventListener("click", () => pick(i));
      box.appendChild(card);
    });
  }

  // pick marks pack i as the one the button pays for.
  function pick(i, quiet) {
    if (!data.packs.length) return;
    if (!$("packs").children.length) renderPacks();
    picked = Math.max(0, Math.min(data.packs.length - 1, i));
    [...$("packs").children].forEach((card, j) => {
      const on = j === picked;
      card.setAttribute("aria-checked", String(on));
      card.tabIndex = on ? 0 : -1;
    });
    if (!quiet && tg && tg.HapticFeedback) tg.HapticFeedback.selectionChanged();
    showAfter();
  }

  function showAfter() {
    const p = data.packs[picked];
    $("after").innerHTML = `Sotib olgandan keyin: <b>${fmt(data.grams + p.stars)} gram</b>`;
    const pay = $("pay");
    if (!pay.dataset.busy) pay.textContent = `⭐ ${fmt(p.stars)} · Sotib olish`;
  }

  // Arrow keys move the pick, as in any group of radio buttons.
  $("packs").addEventListener("keydown", (e) => {
    const by = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
    if (!by) return;
    e.preventDefault();
    pick(picked + by);
    $("packs").children[picked].focus();
  });

  let toastTimer = 0;
  function toast(text) {
    const el = $("toast");
    el.textContent = text;
    el.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { el.hidden = true; }, 3500);
  }

  function bump() {
    const balance = $("balance");
    balance.classList.remove("bump");
    void balance.offsetWidth;
    balance.classList.add("bump");
  }

  // pay opens the pack's invoice, says how it went, and on payment looks
  // again until the grams have grown, as the bot hears of the payment a
  // moment after the page does.
  async function pay() {
    const button = $("pay");
    if (button.dataset.busy) return;
    const pack = data.packs[picked];
    const before = data.grams;
    button.disabled = true;
    button.dataset.busy = "1";
    button.textContent = "Ochilmoqda…";
    const restore = () => { button.disabled = false; delete button.dataset.busy; showAfter(); };
    try {
      const { link } = await api("invoice", { pack: pack.id });
      if (!tg || !tg.openInvoice) { location.href = link; return; }
      tg.openInvoice(link, (status) => {
        restore();
        if (status === "paid") {
          if (tg.HapticFeedback) tg.HapticFeedback.notificationOccurred("success");
          toast(`✅ To'lov qabul qilindi: +${fmt(pack.stars)} gram`);
          let tries = 0;
          const again = async () => {
            await load(false);
            if (data.grams !== before) bump();
            else if (++tries < 6) setTimeout(again, 1500);
          };
          setTimeout(again, 1200);
        } else if (status === "cancelled") {
          toast("To'lov bekor qilindi");
        } else if (status === "failed") {
          toast("To'lov amalga oshmadi");
        }
      });
    } catch (e) {
      restore();
      toast(errors[e.message] || "To'lovni ochib bo'lmadi, qayta urinib ko'ring.");
    }
  }
  $("pay").addEventListener("click", pay);

  load(true);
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
