<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { afterNavigate, goto } from '$app/navigation';
  import { api, apiUrl, type DemoIdentity } from '../api';
  import { buildFlavor } from '../build-info';
  import { LOCALES, NAV_LABEL_KEYS, translate } from '../i18n';
  import { landingForRole, session, signOut, switchDemoUser, uiRole } from '../auth';
  import { eventTitle } from '../event-title';
  import { loadEventBrand } from '../event-brand';
  import { appMode, setAppMode } from '../demo-replay';
  import {
    canUseOnPhone, currentRole, HOME_ROUTE, isPhoneWidth, itemsForRole,
    MOBILE_PRIMARY_HREFS, NAV_GROUPS, phoneHome, qaFullPhone, type NavItem, type Role,
  } from '../nav';

  // Short labels keep the bottom bar legible on 320-390px phones; the drawer
  // still shows the full destination names.
  const MOBILE_SHORT_LABELS: Record<string, string> = {
    '/public': 'Public',
    '/brackets': 'Brackets',
    '/tables': 'Tables',
    '/simulate': 'Replay',
    '/event': 'Event',
  };

  let expanded = false;
  let mobileOpen = false;
  let role: Role = 'runner';
  let items: NavItem[] = [];
  let isMobile = false;
  let isPhone = false;
  let identities: DemoIdentity[] = [];
  let identityId = '';
  let switching = false;
  let switchError = '';
  let qaOpen = false;
  let openGroups = new Set<string>();
  let activePath = '';
  let navWidth = 244;
  let resizing = false;
  let logoUrl = '';
  let locale = 'en';
  function applyLocale(id: string) {
    locale = id;
    try { localStorage.setItem('j3-locale', id); } catch { /* ignore */ }
    if (typeof document !== 'undefined') {
      document.documentElement.lang = id;
      document.documentElement.dir = LOCALES.find((entry) => entry.id === id)?.dir ?? 'ltr';
    }
  }
  function navText(label: string): string {
    const key = NAV_LABEL_KEYS[label];
    return key ? translate(locale, key) : label;
  }

  async function loadLogo() {
    try {
      await loadEventBrand();
      const root = document.documentElement;
      const raw = getComputedStyle(root).getPropertyValue('--event-logo').trim();
      if (raw) logoUrl = raw.replace(/^url\(['"]?|['"]?\)$/g, '');
    } catch { /* keep empty */ }
  }

  afterNavigate(() => { activePath = window.location.pathname; });

  function visibleItems() {
    return itemsForRole(role).filter((item) => !isPhone || canUseOnPhone(item.href));
  }

  function syncViewport() {
    isMobile = window.innerWidth <= 820;
    isPhone = isPhoneWidth();
    items = visibleItems();
    syncNavWidth();
  }

  function syncNavWidth() {
    const width = isMobile ? 0 : expanded ? navWidth : 76;
    const scale = Math.min(1.08, Math.max(0.82, width / 244));
    document.documentElement.dataset.nav = expanded ? 'wide' : 'compact';
    document.documentElement.style.setProperty('--nav-width', `${width}px`);
    document.documentElement.style.setProperty('--nav-scale', scale.toFixed(2));
  }

  function clampWidth(value: number) {
    return Math.max(180, Math.min(380, Math.round(value)));
  }

  function persistWidth() {
    localStorage.setItem('j3-nav-width', String(navWidth));
    syncNavWidth();
  }

  function startResize(event: PointerEvent) {
    event.preventDefault();
    resizing = true;
    document.body.style.cursor = 'col-resize';
    document.body.style.userSelect = 'none';
    window.addEventListener('pointermove', resizeMove);
    window.addEventListener('pointerup', stopResize);
  }

  function resizeMove(event: PointerEvent) {
    if (!resizing) return;
    navWidth = clampWidth(event.clientX);
    persistWidth();
  }

  function stopResize() {
    resizing = false;
    document.body.style.cursor = '';
    document.body.style.userSelect = '';
    window.removeEventListener('pointermove', resizeMove);
    window.removeEventListener('pointerup', stopResize);
  }

  function nudgeResize(event: KeyboardEvent) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    navWidth = clampWidth(navWidth + (event.key === 'ArrowRight' ? 16 : -16));
    persistWidth();
  }

  $: mobileItems = (() => {
    const primary = MOBILE_PRIMARY_HREFS
      .map((href) => items.find((item) => item.href === href))
      .filter((item): item is NavItem => Boolean(item));
    const extras = items.filter((item) => item.group !== 'QA tools' && !primary.includes(item));
    return [...primary, ...extras].slice(0, 5);
  })();

  function syncSession() {
    const active = session();
    role = active ? uiRole(active.role) : currentRole();
    items = visibleItems();
    identityId = active?.userId ?? '';
  }

  async function loadIdentities() {
    try {
      const response = await api.identities();
      identities = response.identities;
      if (response.current) identityId = response.current.id;
    } catch {
      identities = [];
    }
  }

  onMount(() => {
    applyLocale(localStorage.getItem('j3-locale') || 'en');
    expanded = localStorage.getItem('j3-nav-expanded') === '1';
    navWidth = clampWidth(Number(localStorage.getItem('j3-nav-width')) || 244);
    qaOpen = localStorage.getItem('j3-nav-qa') === '1';
    openGroups = new Set(NAV_GROUPS);
    activePath = window.location.pathname;
    syncViewport();
    syncNavWidth();
    syncSession();
    void loadIdentities();
    void loadLogo();
    window.addEventListener('resize', syncViewport);
    window.addEventListener('j3-session-changed', syncSession);
    return () => {
      stopResize();
      window.removeEventListener('resize', syncViewport);
      window.removeEventListener('j3-session-changed', syncSession);
    };
  });

  let drawerEl: HTMLElement | null = null;
  let menuButton: HTMLButtonElement | null = null;

  async function toggle() {
    if (isMobile) {
      mobileOpen = !mobileOpen;
      if (mobileOpen) {
        // Modal drawer: lock the page, move focus in, and keep Tab inside.
        document.body.classList.add('drawer-open');
        await tick();
        drawerEl?.querySelector<HTMLElement>('button, a[href], input, select')?.focus();
      } else {
        closeMobile();
      }
    } else {
      expanded = !expanded;
      localStorage.setItem('j3-nav-expanded', expanded ? '1' : '0');
      syncNavWidth();
    }
  }
  function closeMobile() {
    const wasOpen = mobileOpen;
    mobileOpen = false;
    document.body.classList.remove('drawer-open');
    if (wasOpen) menuButton?.focus();
  }
  function trapDrawerFocus(event: KeyboardEvent) {
    if (event.key !== 'Tab' || !drawerEl) return;
    const focusable = Array.from(drawerEl.querySelectorAll<HTMLElement>(
      'a[href], button:not([disabled]), input, select, textarea, [tabindex]:not([tabindex="-1"])',
    )).filter((element) => element.offsetParent !== null);
    if (focusable.length === 0) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }
  function normalizePath(p: string) {
    return (p.split('?')[0].split('#')[0].replace(/\/+$/, '') || '/');
  }
  function isActive(href: string) {
    const path = normalizePath(activePath || window.location.pathname);
    const h = normalizePath(href);
    return h === '/' ? path === '/' : path === h || path.startsWith(`${h}/`);
  }
  function toggleQa() {
    qaOpen = !qaOpen;
    localStorage.setItem('j3-nav-qa', qaOpen ? '1' : '0');
  }
  function toggleGroup(group: string) {
    if (openGroups.has(group)) openGroups.delete(group); else openGroups.add(group);
    openGroups = openGroups; // reactivity
  }
  function groupOpen(group: string) {
    return openGroups.has(group);
  }
  function startTour() {
    mobileOpen = false;
    window.dispatchEvent(new CustomEvent('j3-start-tour', { detail: { role } }));
  }
  async function changeIdentity(value: string) {
    if (!value || value === identityId || switching) return;
    switching = true;
    switchError = '';
    try {
      const next = await switchDemoUser(value);
      role = uiRole(next.role);
      items = visibleItems();
      await goto(isPhone ? phoneHome(role) : landingForRole(next.role));
    } catch (e) {
      switchError = e instanceof Error ? e.message : String(e);
    } finally {
      switching = false;
    }
  }
</script>

<svelte:window on:keydown={(event) => { if (event.key === 'Escape') closeMobile(); }} />

{#if isMobile}
  <header class="mobile-bar">
    <a class="brand-mark" href={HOME_ROUTE} aria-label="Public dashboard" on:click={closeMobile}>
      {#if logoUrl}<img class="logo-img" src={apiUrl(logoUrl)} alt="" />{:else}J3{/if}
    </a>
    <div class="mobile-bar-center" title={$eventTitle}>
      <span class="mobile-event-label">Event</span>
      <span class="mobile-event-title">{$eventTitle}</span>
    </div>
    <div class="mobile-bar-actions">
      <!-- Settings is a first-class mobile destination: one tap from any screen. -->
      <a class="bar-icon" href="/settings" aria-label="Settings" title="Settings" on:click={closeMobile}>⚙️</a>
      <button class="hamburger" data-guide="nav-mobile-menu" bind:this={menuButton} aria-label="Open navigation" aria-expanded={mobileOpen} on:click={toggle}>☰</button>
    </div>
  </header>

  {#if mobileOpen}
    <button class="scrim" aria-label="Close navigation" on:click={closeMobile}></button>
    <div class="mobile-drawer" bind:this={drawerEl} role="dialog" aria-modal="true" aria-label="Navigation" tabindex="-1" on:keydown={trapDrawerFocus}>
      <div class="drawer-head">
        <button class="close-btn" aria-label="Close navigation" on:click={closeMobile}>✕</button>
        <span class="drawer-title">{$eventTitle}</span>
      </div>
      <div class="mode-switch drawer" role="group" aria-label="Application mode">
        <button class:active={$appMode === 'live'} aria-pressed={$appMode === 'live'} on:click={() => { setAppMode('live'); closeMobile(); }}>● <span>Live event</span></button>
        <button class:active={$appMode === 'sim'} aria-pressed={$appMode === 'sim'} on:click={() => { setAppMode('sim'); closeMobile(); }}>🎬 <span>Simulated</span></button>
      </div>
      <nav aria-label="Main navigation">
        {#each NAV_GROUPS as group}
          {@const groupItemsForRole = items.filter((item) => item.group === group)}
          {#if groupItemsForRole.length}
            {#if group === 'QA tools'}
              <button class="group-toggle" aria-expanded={qaOpen} on:click={toggleQa}>{qaOpen ? '▾' : '▸'} {group}</button>
            {:else}
              <button class="group-toggle" aria-expanded={groupOpen(group)} on:click={() => toggleGroup(group)}>{groupOpen(group) ? '▾' : '▸'} {group}</button>
            {/if}
            {#if (group === 'QA tools' && qaOpen) || (group !== 'QA tools' && groupOpen(group))}
              {#each groupItemsForRole as item (item.href)}
                <a class="drawer-item" class:active={isActive(item.href)} aria-current={isActive(item.href) ? 'page' : undefined}
                  href={item.href} on:click={closeMobile}>
                  <span class="drawer-icon">{item.icon}</span>
                  <span class="drawer-label">{navText(item.label)}</span>
                  <span class="drawer-chevron">›</span>
                </a>
              {/each}
            {/if}
          {/if}
        {/each}
      </nav>
      {#if isPhone && !qaFullPhone}
        <p class="phone-note">Phone view shows public, participant, club and guardian screens. Scoring, setup and audit tools are on tablet or desktop.</p>
      {:else if isPhone && qaFullPhone}
        <p class="phone-note">QA phone build: every operator screen is unlocked for local end-to-end testing.</p>
      {/if}
      {#if isPhone}
        <p class="build-flavor">Build · {buildFlavor}</p>
      {/if}
      <button class="help-btn" data-guide="nav-help-full" aria-label="Start guided tour" on:click={startTour}>❓ Help & guided tour</button>
      <div class="role-picker" class:hidden={identities.length === 0}>
        <span class="muted small">Demo identity · sign in as</span>
        <select
          value={identityId}
          disabled={switching || identities.length === 0}
          on:change={(event) => changeIdentity((event.target as HTMLSelectElement).value)}
          aria-label="Sign in as demo user"
        >
          {#if identities.length === 0}
            <option value="">Loading demo accounts…</option>
          {:else}
            {#each identities as identity (identity.id)}
              <option value={identity.id}>{identity.name} · {identity.roleLabel}</option>
            {/each}
          {/if}
        </select>
        {#if switchError}<span class="muted small">{switchError}</span>{/if}
      </div>
      <button class="help-btn" on:click={async () => { await signOut(); await goto('/login'); }}>⏏ Sign out</button>
      <label class="locale-picker">Language
        <select value={locale} on:change={(event) => applyLocale((event.target as HTMLSelectElement).value)}>
          {#each LOCALES as entry}<option value={entry.id}>{entry.label}</option>{/each}
        </select>
      </label>
      <a class="help-btn" href="/settings" on:click={closeMobile}>⚙️ Settings &amp; accessibility</a>
    </div>
  {/if}
{:else}
  <aside class:collapsed={!expanded} class="nav-shell">
    <div class="nav-head">
      <a class="brand-mark" href={HOME_ROUTE} aria-label="Public dashboard">
        {#if logoUrl}<img class="logo-img" src={apiUrl(logoUrl)} alt="" />{:else}J3{/if}
      </a>
      <button class="hamburger" aria-label={expanded ? 'Collapse navigation' : 'Expand navigation'} aria-expanded={expanded} on:click={toggle}>
        {expanded ? '✕' : '☰'}
      </button>
    </div>
    {#if expanded}
      <div class="event-card" title={$eventTitle}>
        <span class="event-card-label">Event</span>
        <span class="event-card-title">{$eventTitle}</span>
      </div>
    {/if}
    <div class="mode-switch" class:compact={!expanded} role="group" aria-label="Application mode">
      <button class:active={$appMode === 'live'} aria-label="Switch to live event mode" aria-pressed={$appMode === 'live'} title="Live event" on:click={() => setAppMode('live')}>
        ● {#if expanded}<span>Live event</span>{/if}
      </button>
      <button class:active={$appMode === 'sim'} aria-label="Switch to simulated tournament mode" aria-pressed={$appMode === 'sim'} title="Simulated tournament" on:click={() => setAppMode('sim')}>
        🎬 {#if expanded}<span>Simulated</span>{/if}
      </button>
    </div>
    <button class="help-btn" data-guide="nav-help-compact" aria-label="Start guided tour" title="Guided tour" on:click={startTour}>
      ❓{#if expanded}<span>Help & guided tour</span>{/if}
    </button>

    <nav aria-label="Main navigation">
      {#each NAV_GROUPS as group}
        {@const groupItemsForRole = items.filter((item) => item.group === group)}
        {#if groupItemsForRole.length}
          {#if expanded}
            {#if group === 'QA tools'}
              <button class="group-toggle" aria-expanded={qaOpen} on:click={toggleQa}>{qaOpen ? '▾' : '▸'} {group}</button>
            {:else}
              <button class="group-toggle" aria-expanded={groupOpen(group)} on:click={() => toggleGroup(group)}>{groupOpen(group) ? '▾' : '▸'} {group}</button>
            {/if}
          {:else}
            <div class="group-divider" aria-hidden="true"></div>
          {/if}
          {#if expanded && group === 'QA tools' && !qaOpen}
            <!-- collapsed by default: QA tools stay out of the event-day way -->
          {:else if expanded && group !== 'QA tools' && !groupOpen(group)}
            <!-- group collapsed by user -->
          {:else}
            {#each groupItemsForRole as item (item.href)}
              <a class="nav-item" class:icon-only={!expanded} class:active={isActive(item.href)}
                aria-current={isActive(item.href) ? 'page' : undefined}
                href={item.href} title={item.label} aria-label={item.label}>
                <span class="icon">{item.icon}</span>
                {#if expanded}<span class="label">{navText(item.label)}</span>{/if}
              </a>
            {/each}
          {/if}
        {/if}
      {/each}
    </nav>

    {#if expanded}
      <div class="role-picker" class:hidden={identities.length === 0}>
        <span class="muted small">Demo identity · sign in as</span>
        <select
          value={identityId}
          disabled={switching || identities.length === 0}
          on:change={(event) => changeIdentity((event.target as HTMLSelectElement).value)}
          aria-label="Sign in as demo user"
        >
          {#if identities.length === 0}
            <option value="">Loading demo accounts…</option>
          {:else}
            {#each identities as identity (identity.id)}
              <option value={identity.id}>{identity.name} · {identity.roleLabel}</option>
            {/each}
          {/if}
        </select>
        <span class="muted small">{items.length} available views</span>
        {#if switchError}<span class="muted small">{switchError}</span>{/if}
        <button class="help-btn" on:click={async () => { await signOut(); await goto('/login'); }}>⏏ Sign out</button>
        <label class="locale-picker">Language
          <select value={locale} on:change={(event) => applyLocale((event.target as HTMLSelectElement).value)}>
            {#each LOCALES as entry}<option value={entry.id}>{entry.label}</option>{/each}
          </select>
        </label>
      </div>
    {:else}
      <div class="collapsed-role" title="Viewing as {role}">{role.slice(0, 1).toUpperCase()}</div>
    {/if}
    {#if expanded && !isMobile}
      <button type="button" class="resize-handle" aria-label="Resize navigation"
        title="Drag or use arrow keys to resize navigation" on:pointerdown={startResize} on:keydown={nudgeResize}></button>
    {/if}
  </aside>
{/if}

<style>
  .nav-shell {
    position:fixed; top:0; left:0; bottom:0; z-index:800;
    width:var(--nav-width, 244px); font-size:calc(1rem * var(--nav-scale, 1));
    background:var(--brand-surface-2); border-right:1px solid var(--brand-border);
    display:flex; flex-direction:column; padding:18px 12px; gap:10px;
    box-shadow:8px 0 30px rgba(0,0,0,.25); transition:width .12s ease;
  }
  .nav-shell.collapsed { width:76px; padding:18px 10px; align-items:center; }
  .resize-handle {
    position:absolute; top:0; right:-3px; bottom:0; width:8px; cursor:col-resize;
    background:transparent; border:0; border-right:3px solid transparent; padding:0; transition:border-color .16s ease;
  }
  .resize-handle:hover, .resize-handle:focus-visible, .resize-handle:active {
    border-right-color:var(--brand-primary); outline:none;
    box-shadow:6px 0 18px rgba(0,0,0,.3);
  }
  .nav-head { display:flex; align-items:center; justify-content:space-between; gap:10px; min-height:46px; padding:2px 4px 8px; }
  .nav-shell.collapsed .nav-head { flex-direction:column; gap:8px; width:100%; padding:2px 0 10px; }
  .event-card { display:grid; gap:2px; min-width:0; padding:10px 12px; border-radius:12px; background:var(--brand-surface-3); border:1px solid var(--brand-border); }
  .event-card-label, .mobile-event-label { text-transform:uppercase; letter-spacing:.14em; font-size:.58rem; font-weight:900; color:var(--brand-muted); }
  .event-card-title { font-family:var(--font-display); font-weight:800; font-size:.88em; line-height:1.25; min-width:0; overflow:hidden; overflow-wrap:anywhere; display:-webkit-box; -webkit-line-clamp:2; line-clamp:2; -webkit-box-orient:vertical; }
  .mode-switch { display:grid; grid-template-columns:1fr 1fr; gap:4px; padding:4px; border-radius:12px; background:var(--brand-surface-3); border:1px solid var(--brand-border); }
  .mode-switch button { display:flex; align-items:center; justify-content:center; gap:5px; min-width:0; padding:7px 6px; border-radius:9px; border:1px solid transparent; background:transparent; color:var(--brand-muted); cursor:pointer; font-size:.72em; font-weight:800; white-space:nowrap; }
  .mode-switch button:hover { color:var(--brand-ink); }
  .mode-switch button.active { border-color:var(--brand-accent); background:var(--brand-primary-fill); color:var(--brand-on-primary); box-shadow:0 0 14px color-mix(in srgb, var(--brand-accent) 30%, transparent); }
  .mode-switch.compact { grid-template-columns:1fr; width:52px; margin:0 auto; }
  .mode-switch.compact button { padding:8px 0; font-size:.95em; }
  .mode-switch.compact button.active { box-shadow:inset 3px 0 0 var(--brand-accent); }
  .mode-switch.drawer { grid-template-columns:1fr 1fr; }
  .hamburger { background:var(--brand-surface-3); border:1px solid var(--brand-border); color:var(--brand-ink); border-radius:9px; padding:8px 10px; cursor:pointer; line-height:1; font-size:1em; min-width:38px; }
  .nav-shell.collapsed .hamburger { margin:0 auto; }
  nav { display:grid; gap:2px; overflow-y:auto; flex:1; width:100%; scrollbar-width:thin; }
  .group-toggle { margin:12px 8px 4px; font-size:.65em; letter-spacing:.14em; text-transform:uppercase; color:var(--brand-muted); font-weight:900; }
  .group-toggle { width:calc(100% - 16px); text-align:left; background:none; border:0; cursor:pointer; padding:4px 0; }
  .group-toggle:hover { color:var(--brand-ink); }
  .group-divider { height:1px; background:var(--brand-border); margin:8px 10px 5px; }
  .nav-item { display:flex; gap:12px; align-items:center; min-height:42px; padding:10px 12px; border-radius:11px; color:var(--brand-muted); text-decoration:none; font-size:.86em; white-space:nowrap; border-left:3px solid transparent; }
  .nav-item .icon { font-size:1.1em; width:24px; text-align:center; flex:none; }
  .nav-item:hover, .nav-item:focus-visible { background:var(--brand-surface-3); color:var(--brand-ink); text-decoration:none; }
  .nav-item.active {
    background:linear-gradient(90deg, color-mix(in srgb, var(--brand-primary) 30%, var(--brand-surface-3)), var(--brand-surface-3));
    color:var(--brand-ink); border-left-color:var(--brand-primary); font-weight:800;
    box-shadow:inset 4px 0 0 var(--brand-accent), 0 0 0 1px color-mix(in srgb, var(--brand-primary) 45%, transparent);
  }
  :global([data-theme='street']) .nav-item.active {
    border-left-color:var(--brand-accent);
    box-shadow:inset 4px 0 0 var(--brand-accent), 0 0 20px color-mix(in srgb, var(--brand-accent) 35%, transparent);
  }
  .nav-item.icon-only { justify-content:center; padding:12px 0; }
  .nav-shell.collapsed .nav-item { padding-left:9px; }
  .help-btn { display:flex; gap:10px; align-items:center; width:100%; padding:10px 12px; border-radius:10px; border:1px solid var(--brand-border); background:var(--brand-surface-3); color:var(--brand-ink); cursor:pointer; font-size:.86em; }
  .nav-shell.collapsed .help-btn { justify-content:center; padding:11px 0; }
  .role-picker { display:grid; gap:7px; min-width:0; padding:14px 8px 4px; border-top:1px solid var(--brand-border); overflow:hidden; }
  .role-picker select { width:100%; max-width:100%; min-width:0; padding:9px; border-radius:9px; background:var(--brand-surface-3); color:var(--brand-ink); border:1px solid var(--brand-border); font-size:.86em; }
  .collapsed-role { width:38px; height:38px; border-radius:50%; display:grid; place-items:center; background:var(--brand-primary); color:var(--brand-on-primary); font-weight:800; margin-top:auto; }
  .mobile-bar { position:fixed; top:0; left:0; right:0; z-index:810; display:flex; align-items:center; justify-content:space-between; gap:10px; padding:calc(8px + var(--safe-top)) calc(12px + var(--safe-right)) 10px calc(12px + var(--safe-left)); background:var(--brand-surface-2); border-bottom:1px solid var(--brand-border); }
  .brand-mark { width:44px; height:44px; border-radius:0; display:flex; align-items:center; justify-content:center; background:var(--brand-primary-fill); color:var(--brand-on-primary); font-family:var(--font-display); font-weight:900; font-size:1.25rem; line-height:1; flex:none; overflow:hidden; }
  .brand-mark .logo-img { width:100%; height:100%; object-fit:contain; border-radius:0; }
  .mobile-bar-actions { display:flex; align-items:center; gap:8px; flex:none; }
  .mobile-bar .bar-icon { width:44px; height:44px; display:grid; place-items:center; border-radius:11px; border:1px solid var(--brand-border); background:var(--brand-surface-3); font-size:1.1rem; text-decoration:none; }
  .mobile-bar-center { display:flex; flex-direction:column; gap:1px; min-width:0; flex:1; }
  .mobile-bar-center .mobile-event-label { text-transform:uppercase; letter-spacing:.14em; font-size:.62rem; font-weight:900; color:var(--brand-muted); }
  .mobile-bar-center .mobile-event-title { font-family:var(--font-display); font-weight:800; font-size:.86rem; line-height:1.15; min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; color:var(--brand-ink); }
  .mobile-bar .hamburger { background:var(--brand-surface-3); border:1px solid var(--brand-border); color:var(--brand-ink); border-radius:11px; padding:9px 11px; cursor:pointer; line-height:1; font-size:1.15rem; min-width:44px; height:44px; display:grid; place-items:center; }
  .mobile-bar .hamburger:hover { background:color-mix(in srgb, var(--brand-primary) 12%, var(--brand-surface-3)); border-color:var(--brand-primary); }
  .close-btn { background:transparent; border:0; color:var(--brand-ink); font-size:1.25rem; line-height:1; padding:6px; border-radius:10px; cursor:pointer; flex:none; }
  .close-btn:hover { background:color-mix(in srgb, var(--brand-primary) 12%, var(--brand-surface-3)); }
  .drawer-title { font-family:var(--font-display); font-weight:800; font-size:1.05rem; line-height:1.2; min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; color:var(--brand-ink); padding-right:6px; }
  :global(body.drawer-open) { overflow: hidden; }
  .role-picker.hidden { display:none; }
  .locale-picker { display:flex; align-items:center; gap:8px; font-size:.78rem; color:var(--brand-muted); }
  .locale-picker select { padding:6px 8px; border-radius:0; background:var(--brand-surface-3); border:1px solid var(--brand-border); color:var(--brand-ink); }
  .mobile-drawer { position:fixed; top:0; right:0; bottom:0; width:min(92vw, 360px); z-index:830; background:var(--brand-surface-2); border-left:1px solid var(--brand-border); padding:calc(18px + var(--safe-top)) 18px calc(20px + var(--safe-bottom)) 18px; display:flex; flex-direction:column; gap:14px; box-shadow:-20px 0 52px rgba(0,0,0,.5); animation:slide var(--motion-base) var(--ease-out); overflow-y:auto; }
  .drawer-head { display:flex; align-items:center; justify-content:space-between; gap:10px; min-width:0; padding-bottom:10px; border-bottom:1px solid var(--brand-border); margin-bottom:2px; }
  .drawer-head .drawer-title { flex:1; }
  .mobile-drawer nav { display:grid; gap:2px; overflow-y:auto; flex:1; }
    .mobile-drawer .group-toggle { width:100%; text-align:left; background:none; border:0; cursor:pointer; padding:6px 0; color:var(--brand-muted); font-weight:800; font-size:.75rem; letter-spacing:.12em; text-transform:uppercase; display:flex; align-items:center; gap:6px; }
  .mobile-drawer .group-toggle:hover { color:var(--brand-ink); }
  .drawer-item { display:flex; align-items:center; justify-content:space-between; gap:12px; min-height:52px; padding:12px 14px; border-radius:13px; color:var(--brand-muted); text-decoration:none; font-size:.95rem; font-weight:600; border:1px solid transparent; background:transparent; }
  .drawer-item .drawer-icon { font-size:1.2rem; width:26px; text-align:center; flex:none; }
  .drawer-item .drawer-label { flex:1; min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  .drawer-item .drawer-chevron { font-size:.65rem; color:var(--brand-muted); flex:none; }
  .drawer-item:hover { background:var(--brand-surface-3); color:var(--brand-ink); border-color:color-mix(in srgb, var(--brand-primary) 30%, transparent); text-decoration:none; }
  .drawer-item.active { background:color-mix(in srgb, var(--brand-primary) 14%, var(--brand-surface-3)); color:var(--brand-ink); border-left:4px solid var(--brand-primary); padding-left:10px; font-weight:800; box-shadow:inset 0 0 0 1px color-mix(in srgb, var(--brand-primary) 45%, transparent); }
  .drawer-item.active .drawer-chevron { color:var(--brand-primary); }
  .phone-note { margin:0; padding:12px 14px; border-radius:12px; background:var(--brand-surface-3); border:1px solid var(--brand-border); color:var(--brand-muted); font-size:.76rem; line-height:1.5; }
  .build-flavor { margin:0; color:var(--brand-muted); font-size:.68rem; letter-spacing:.08em; text-transform:uppercase; }
  @keyframes slide { from { transform:translateX(100%); } to { transform:none; } }
</style>
