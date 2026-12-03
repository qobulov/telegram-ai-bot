// Asks, once on a device, someone who opened one of the bot's apps without
// ever starting the bot to let it write to them. It is Telegram's own popup,
// one tap; whoever allows it is to the bot as one who pressed Start, so it
// can write to them and read their profile.
"use strict";

(function () {
  const tg = window.Telegram && window.Telegram.WebApp;
  const user = tg && tg.initDataUnsafe && tg.initDataUnsafe.user;
  if (!user || user.allows_write_to_pm || !tg.requestWriteAccess) return;
  if (!tg.isVersionAtLeast || !tg.isVersionAtLeast("6.9")) return;
  const asked = "bot-write-access-asked";
  try {
    if (localStorage.getItem(asked)) return;
    localStorage.setItem(asked, new Date().toISOString());
  } catch (error) {
    return; // with no storage it would ask every time: better not at all
  }
  // After the page has drawn, so that the popup does not cover it loading.
  setTimeout(() => tg.requestWriteAccess(), 1500);
})();
