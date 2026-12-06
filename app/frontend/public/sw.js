self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));
// shortcut: no offline cache (review data must be live), add one only if offline reading is requested.
self.addEventListener("fetch", () => {});
