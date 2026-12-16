/// <reference types="@sveltejs/kit" />
/// <reference no-default-lib="true"/>
/// <reference lib="esnext" />
/// <reference lib="webworker" />
import { immutable, assets, prerendered } from '$app/manifest';
import { version } from '$app/env';
import { resolve } from '$app/paths';

declare const self: ServiceWorkerGlobalScope;

const CACHE = `j3-${version}`;
// Keep only real path strings. A non-string entry (seen in dev for resolve()
// results) would be fetched as "[object Object]", 404, and abort the whole
// cache.addAll install.
const ASSETS = [...immutable, ...assets, ...prerendered, resolve('/'), resolve('/manifest.webmanifest')]
  .filter((entry): entry is string => typeof entry === 'string' && entry.startsWith('/'));

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(CACHE).then((cache) => cache.addAll(ASSETS)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k)))).then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return; // never cache mutations/secrets
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  // API reads: network-first, fallback to cache. Only public event data is
  // cached: auth, the never-ending SSE stream, credentials, admin/audit and
  // per-user data must never be persisted in Cache Storage.
  const cacheableAPI = [
    '/api/v1/version', '/api/v1/roles', '/api/v1/demo/event', '/api/v1/demo/fights',
    '/api/v1/demo/standings', '/api/v1/demo/brackets', '/api/v1/demo/pools',
    '/api/v1/demo/medals', '/api/v1/demo/schedule', '/api/v1/demo/kata',
    '/api/v1/demo/team-rankings', '/api/v1/demo/techniques', '/api/v1/demo/belts',
    '/api/v1/demo/announcements', '/api/v1/demo/suggestions', '/api/v1/demo/event-config',
  ];
  if (url.pathname.startsWith('/api/') || url.pathname === '/healthz') {
    if (url.pathname.startsWith('/api/v1/auth')) return;
    if (url.pathname === '/api/v1/events/stream' || request.headers.get('Accept') === 'text/event-stream') return;
    if (url.pathname.startsWith('/api/') && !cacheableAPI.some((prefix) => url.pathname === prefix)) return;
    event.respondWith((async () => {
      try {
        const fresh = await fetch(request);
        if (fresh.ok) {
          const cache = await caches.open(CACHE);
          cache.put(request, fresh.clone()).catch(() => {});
        }
        return fresh;
      } catch {
        const cached = await caches.match(request);
        if (cached) return cached;
        return new Response(JSON.stringify({ error: 'offline' }), { status: 503, headers: { 'Content-Type': 'application/json' } });
      }
    })());
    return;
  }

  // App shell + assets: cache-first, fallback to network, then shell.
  event.respondWith((async () => {
    const cached = await caches.match(request);
    if (cached) return cached;
    try { return await fetch(request); } catch { return (await caches.match('/')) ?? new Response('offline', { status: 503 }); }
  })());
});
