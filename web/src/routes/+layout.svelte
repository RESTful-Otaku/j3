<script lang="ts">
  import { onMount } from 'svelte';
  import '../app.css';
  import ToastHost from '../lib/components/ToastHost.svelte';
  import NavShell from '../lib/components/NavShell.svelte';
  import DemoReplay from '../lib/components/DemoReplay.svelte';
  import TourOverlay from '../lib/components/TourOverlay.svelte';
  import { afterNavigate, goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { ensureQaFirstRun, session, syncRoleFromSession, uiRole } from '../lib/auth';
  import { setRole } from '../lib/nav';
  import { apiUrl, authSettled, flushOutbox } from '../lib/api';
  import { notifySuccess } from '../lib/toast';
  import { canAccessPath, currentRole, isPhoneWidth, phoneHome } from '../lib/nav';
  import { labelTableRows } from '../lib/responsive';
  import { loadEventBrand } from '../lib/event-brand';
  import { initTheme } from '../lib/theme';
  import { initAccessibility } from '../lib/accessibility';
  import { initReplayUrl, syncReplayUrl } from '../lib/demo-replay';

  let mobile = false;
  let phone = false;
  let ready = false;
  let contentEl: HTMLDivElement;
  let online = true;
  let docsRoute = false;
  let chromeless = false;
  let replayConsole = false;

  function syncRoute() {
    const path = window.location.pathname;
    docsRoute = path.startsWith('/docs') || path === '/apidocs';
    // Broadcast overlay is embedded (OBS/browser source): no app chrome and a
    // transparent page so it composites over the stream.
    chromeless = path === '/overlay';
    // The full replay console owns playback while it is open.
    replayConsole = path === '/simulate';
    document.documentElement.dataset.chromeless = chromeless ? 'on' : 'off';
  }

  async function guard() {
    if (typeof window === 'undefined') return;
    // On a cold load the lazy demo sign-in may still be in flight; redirecting
    // before it settles would bounce an operator route to '/'.
    if (!session()) await authSettled();
    syncRoleFromSession();
    const role = currentRole();
    const path = window.location.pathname;
    if (phone && path === '/') {
      void goto(phoneHome(role));
      return;
    }
    if (!canAccessPath(role, path, phone)) {
      void goto(phone ? phoneHome(role) : '/');
    }
  }

  // Restart the shared view transition on each navigation. Keying the slot
  // would remount pages (and refetch); restarting a CSS animation on the
  // wrapper animates the new content once, without touching page state.
  function animateView() {
    if (!contentEl) return;
    contentEl.classList.remove('view-in');
    void contentEl.offsetWidth;
    contentEl.classList.add('view-in');
  }
  afterNavigate(() => { syncRoute(); labelTableRows(); void guard(); syncReplayUrl(); animateView(); });
  onMount(() => {
    const sync = () => {
      mobile = window.innerWidth <= 820;
      phone = isPhoneWidth(window.innerWidth);
    };
    sync();
    syncRoute();

    const onResize = () => { sync(); void guard(); };
    const onPasswordRequired = () => { void goto('/login?password=1'); };
    window.addEventListener('resize', onResize);
    const onOnline = () => { void flushOutbox().catch(() => {}); };
    window.addEventListener('online', onOnline);
    const onSessionChanged = () => void guard();
    window.addEventListener('j3-session-changed', onSessionChanged);
    window.addEventListener('j3-password-change-required', onPasswordRequired);

    if (typeof navigator !== 'undefined' && 'serviceWorker' in navigator) { navigator.serviceWorker.register(resolve('/') + 'service-worker.js').catch(() => {}); }
    initTheme();
    initAccessibility();
    initReplayUrl();
    void loadEventBrand();
    // QA mobile builds start with seeded data and an admin identity. Hold the
    // first render until that is ready so nobody sees a transient logged-out
    // screen on a phone handed to a demo audience.
    void ensureQaFirstRun().then((qaSession) => {
      if (qaSession) {
        setRole(uiRole(qaSession.role));
        notifySuccess('QA demo ready · signed in as Admin');
      }
      void guard();
      ready = true;
    }).catch(() => {
      void guard();
      ready = true;
    });
    const healthTimer = setInterval(async () => {
      try {
        const response = await fetch(apiUrl('/healthz'), { cache: 'no-store' });
        online = response.ok;
      } catch {
        online = false;
      }
    }, 10000);
    const labelTimer = setInterval(() => labelTableRows(), 1500);
    return () => {
      window.removeEventListener('resize', onResize);
      window.removeEventListener('online', onOnline);
      window.removeEventListener('j3-session-changed', onSessionChanged);
      window.removeEventListener('j3-password-change-required', onPasswordRequired);
      clearInterval(healthTimer);
      clearInterval(labelTimer);
    };
  });
</script>

{#if !docsRoute && !chromeless}<NavShell />{/if}
{#if !docsRoute && !chromeless && !replayConsole}<DemoReplay />{/if}
{#if !chromeless}<div class="link-status" aria-live="polite"><span class:down={!online}></span>{online ? 'Live link' : 'Offline'}</div>{/if}
<ToastHost />
{#if !docsRoute && !chromeless}<TourOverlay />{/if}
<div bind:this={contentEl} class:mobile class:docs={docsRoute} class:chromeless class="app-content view-in">
  {#if ready}<slot />{/if}
</div>

<style>
  .app-content { margin-left:var(--nav-width, 244px); transition:margin-left .2s ease; min-height:100vh; }
  .app-content.docs { margin-left:0; }
  .app-content.chromeless { margin-left:0; padding-top:0; }
  .app-content.mobile {
    padding-top:calc(var(--mobile-bar-height) + var(--safe-top));
    padding-bottom:calc(12px + var(--safe-bottom));
  }
  .link-status { position:fixed; right:12px; bottom:12px; z-index:700; display:flex; align-items:center; gap:6px; padding:6px 10px; border-radius:999px; background:var(--brand-surface-2); border:1px solid var(--brand-border); color:var(--brand-muted); font-size:.72rem; }
  .link-status span { width:8px; height:8px; border-radius:50%; background:var(--win); }
  .link-status span.down { background:var(--loss); }
  @media (max-width: 700px) {
    /* The mobile bar already carries connection state; hide the duplicate. */
    .link-status { display: none; }
  }
</style>
