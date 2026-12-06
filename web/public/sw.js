// Service worker of Hextech Vault. It shows the notifications sent by the Raspberry, and keeps on
// the phone what is needed to look at the collection away from home: the app itself, the last
// answers of the API and the pictures. The Raspberry is always asked first: what is kept is only
// shown when it does not answer, and those answers are marked (X-Offline) so the app can say so.
const SHELL = "hv-shell-v1"; // the page, its scripts, styles, fonts and icons
const DATA = "hv-data-v1"; // last answer of each GET of the API
const PICTURES = "hv-pictures-v1"; // card pictures, as they are seen or warmed
const WAIT = 4000; // ms given to the Raspberry before kept data is shown instead

// Never kept: the download of the whole base, and what belongs to this device's notifications.
const NOT_KEPT = ["/api/backup", "/api/push"];

self.addEventListener("install", (event) => {
  self.skipWaiting();
  event.waitUntil(keepShell().catch(() => {}));
});
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

// Keeps the page and the scripts and styles it names, and forgets those of earlier versions.
async function keepShell() {
  const res = await fetch("/", { cache: "no-store" });
  if (!res.ok) return;
  const html = await res.clone().text();
  const cache = await caches.open(SHELL);
  await cache.put("/", res);
  const named = [...html.matchAll(/["'](\/assets\/[^"']+\.(?:js|css))["']/g)].map((m) => m[1]);
  await Promise.all(named.map(async (url) => (await cache.match(url)) || cache.add(url).catch(() => {})));
  for (const req of await cache.keys()) {
    const path = new URL(req.url).pathname;
    if (/^\/assets\/.*\.(js|css)$/.test(path) && !named.includes(path)) await cache.delete(req);
  }
}

const stamped = (res, offline) => {
  const headers = new Headers(res.headers);
  if (offline) headers.set("X-Offline", "1");
  else headers.set("X-Fetched-At", new Date().toISOString());
  return new Response(res.body, { status: res.status, statusText: res.statusText, headers });
};

// The Raspberry first; what was kept when it fails or takes too long.
async function raspberryFirst(event, cacheName, key, mark) {
  const cache = await caches.open(cacheName);
  const kept = await cache.match(key);
  const asked = fetch(event.request).then(async (res) => {
    if (res.ok) await cache.put(key, mark ? stamped(res.clone(), false) : res.clone());
    return res;
  });
  if (!kept) return asked;
  const fallback = () => (mark ? stamped(kept.clone(), true) : kept.clone());
  event.waitUntil(asked.catch(() => {}));
  return Promise.race([asked.catch(fallback), new Promise((done) => setTimeout(() => done(fallback()), WAIT))]);
}

// What never changes under its name (hashed files, pictures): kept once, then served from the phone.
async function keptFirst(event, cacheName) {
  const cache = await caches.open(cacheName);
  const kept = await cache.match(event.request, { ignoreVary: true });
  if (kept) return kept;
  const res = await fetch(event.request);
  if (res.ok) event.waitUntil(cache.put(event.request, res.clone()));
  return res;
}

self.addEventListener("fetch", (event) => {
  const req = event.request;
  const url = new URL(req.url);
  if (req.method !== "GET" || url.origin !== self.location.origin || url.pathname === "/sw.js") return;
  if (url.pathname.startsWith("/api/")) {
    if (NOT_KEPT.some((p) => url.pathname.startsWith(p))) return;
    return event.respondWith(raspberryFirst(event, DATA, url.pathname + url.search, true));
  }
  if (url.pathname.startsWith("/images/")) return event.respondWith(keptFirst(event, PICTURES));
  if (url.pathname.startsWith("/assets/")) return event.respondWith(keptFirst(event, SHELL));
  if (req.mode === "navigate") {
    // Every page of the app is the same document; a visit that reaches the Raspberry renews what is kept.
    event.waitUntil(keepShell().catch(() => {}));
    return event.respondWith(raspberryFirst(event, SHELL, "/", false));
  }
  event.respondWith(raspberryFirst(event, SHELL, url.pathname, false));
});

// The app names the thumbnails worth keeping; those not yet on the phone are fetched, a few at a time.
self.addEventListener("message", (event) => {
  if (event.data?.type !== "warm" || !Array.isArray(event.data.urls)) return;
  event.waitUntil(
    (async () => {
      const cache = await caches.open(PICTURES);
      const todo = [];
      for (const url of event.data.urls) if (typeof url === "string" && url.startsWith("/images/") && !(await cache.match(url))) todo.push(url);
      const worker = async () => {
        for (let url = todo.pop(); url; url = todo.pop()) {
          try {
            const res = await fetch(url);
            if (res.ok) await cache.put(url, res);
          } catch {
            return; // the Raspberry is gone: the rest will be fetched at the next visit
          }
        }
      };
      todo.reverse();
      // The answers every screen starts from are renewed too, so that a screen not opened lately is there as well.
      const answers = await caches.open(DATA);
      for (const url of Array.isArray(event.data.data) ? event.data.data : []) {
        if (typeof url !== "string" || !url.startsWith("/api/")) continue;
        try {
          const res = await fetch(url);
          if (res.ok) await answers.put(url, stamped(res, false));
        } catch {
          return;
        }
      }
      await Promise.all([worker(), worker(), worker(), worker()]);
    })(),
  );
});

self.addEventListener("push", (event) => {
  let notice = { title: "Hextech Vault", body: "", url: "/" };
  try {
    notice = { ...notice, ...event.data.json() };
  } catch {
    if (event.data) notice.body = event.data.text();
  }
  event.waitUntil(
    self.registration.showNotification(notice.title, { body: notice.body, icon: "/icon-192.png", badge: "/icon-192.png", tag: "riftbound-prix", data: { url: notice.url } }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const url = new URL(event.notification.data?.url || "/", self.location.origin).href;
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((list) => {
      const open = list.find((c) => "focus" in c);
      if (open) return open.navigate(url).then((c) => (c || open).focus()).catch(() => open.focus());
      return self.clients.openWindow(url);
    }),
  );
});
