import { defineConfig, triggers } from "cf/config";

// Render puts a free service to sleep after 15 minutes without a request,
// and the next Telegram message would wait for it to wake.
export default defineConfig({
  worker: {
    name: "maria-ping",
    entrypoint: "./src/index.js",
    compatibilityDate: "2026-12-01",
    workersDev: false,
    triggers: [triggers.scheduled({ schedule: "*/10 * * * *" })],
    observability: { enabled: true },
  },
});
