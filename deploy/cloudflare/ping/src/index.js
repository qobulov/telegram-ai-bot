const HEALTH = "https://telegram-ai-bot-u6g8.onrender.com/healthz";

export default {
  async scheduled() {
    const answer = await fetch(HEALTH, { signal: AbortSignal.timeout(60_000) });
    console.log("healthz", answer.status);
    if (!answer.ok) throw new Error(`healthz answered ${answer.status}`);
  },
};
