// Shows a page of our own when there is no connection. It keeps that page and its style
// sheet, and nothing else: no pass, no visit, no document and no answer of the server.
const cacheName = "offline-2";
const page = "/offline.html";

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(cacheName).then((cache) => cache.addAll([page, "/offline.css"])));
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((names) =>
        Promise.all(names.filter((name) => name !== cacheName).map((name) => caches.delete(name))),
      ),
  );
});

self.addEventListener("fetch", (event) => {
  const { pathname, origin } = new URL(event.request.url);
  // The browser itself takes care of all the rest, and above all of /api/.
  if (event.request.mode === "navigate" && !pathname.startsWith("/api/")) {
    event.respondWith(fetch(event.request).catch(() => caches.match(page)));
  } else if (origin === self.location.origin && pathname === "/offline.css") {
    event.respondWith(caches.match(event.request).then((kept) => kept ?? fetch(event.request)));
  }
});
