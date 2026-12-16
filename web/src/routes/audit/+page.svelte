<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api, type AuditEntry } from '../../lib/api';
  import Pagination from '../../lib/components/Pagination.svelte';
  import { paginate, clampPage } from '../../lib/paginate';

  let entries: AuditEntry[] = [];
  let actor = '';
  let action = '';
  let expandedId: number | null = null;
  const PAGE_SIZES=[10,15,20,50];

  let loadSeq = 0;
  let filterTimer: ReturnType<typeof setTimeout> | undefined;
  function onFilterInput() {
    page = 1;
    if (filterTimer) clearTimeout(filterTimer);
    filterTimer = setTimeout(() => void load(), 250);
  }
  async function load() {
    // Keep the page the user chose: the 4s refresh must not jump to page 1,
    // and a slow older response must not overwrite a newer filter result.
    const seq = ++loadSeq;
    try {
      const next = (await api.audit({ actor, action, limit: 200 })).entries;
      if (seq === loadSeq) entries = next;
    } catch { if (seq === loadSeq) entries = []; }
  }
  onDestroy(() => { if (filterTimer) clearTimeout(filterTimer); });
  onMount(() => {
    void load();
    const handle = setInterval(() => void load(), 4000);
    return () => clearInterval(handle);
  });
  let page = 1;
  let pageSize = 15;
  $: page = clampPage(page, entries.length, pageSize);
  $: paged = paginate(entries, page, pageSize);
  function pretty(value: string) {
    if (!value) return '—';
    try { return JSON.stringify(JSON.parse(value), null, 2); } catch { return value; }
  }
</script>

<svelte:head><title>J3 · Audit trail</title></svelte:head>

<div class="shell">
  <header class="topbar">
    <div class="brand-mark">J3</div>
    <div class="brand-name">Audit trail</div>
    <div class="brand-sub">Who · when · what · how — for runners and officials</div>
  </header>

  <div class="card">
    <div class="section-title"><h2>Filters</h2></div>
    <div class="field-row">
      <input class="tab" style="color:var(--brand-ink); cursor:text;" placeholder="Filter by actor…" bind:value={actor} on:input={onFilterInput} />
      <input class="tab" style="color:var(--brand-ink); cursor:text;" placeholder="Filter by action…" bind:value={action} on:input={onFilterInput} />
      <button class="btn" on:click={() => void load()}>Refresh</button>
    </div>
  </div>

  <div class="card" style="overflow-x:auto;">
    <table style="width:100%; border-collapse:collapse;">
      <thead><tr class="muted small" style="text-align:left;">
        <th style="padding:8px;">Time</th><th>Actor</th><th>Role</th><th>Action</th><th>Target</th><th>Details</th>
      </tr></thead>
      <tbody>
        {#each paged as entry (entry.id)}
          <tr style="border-top:1px solid var(--brand-border);" class="entry">
            <td style="padding:8px;"><span class="small muted">{entry.createdAt}</span></td>
            <td style="padding:8px;"><strong>{entry.actorUserId || 'system'}</strong></td>
            <td style="padding:8px;"><span class="badge spectator">{entry.actorRole}</span></td>
            <td style="padding:8px;"><strong>{entry.action}</strong></td>
            <td style="padding:8px;"><span class="small">{entry.targetType}</span> {entry.targetId}</td>
            <td style="padding:8px;">
              <button class="tab" on:click={() => expandedId = expandedId === entry.id ? null : entry.id}>{expandedId === entry.id ? 'Hide details' : 'View change'}</button>
              {#if expandedId === entry.id}
                <div class="json-card">
                  <pre><strong class="json-row">Before</strong>
{pretty(entry.beforeJson)}

<strong class="json-row">After</strong>
{pretty(entry.afterJson)}</pre>
                </div>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>

  <Pagination total={entries.length} page={page} pageSize={pageSize} pageSizeOptions={PAGE_SIZES} onChange={(p: number, s: number) => {page=p;pageSize=s;}} />
</div>

<style>
  .field-row { display:flex; gap:10px; flex-wrap:wrap; align-items:center; margin-top:12px; margin-bottom:12px; }
  .field-row > * { min-width:0; }
  .json-card { border:1px solid var(--brand-border); border-radius:0; padding:12px 14px; background:var(--brand-surface-3); margin-top:8px; }
  .json-row { font-size:.68rem; text-transform:uppercase; letter-spacing:.14em; font-weight:900; color:var(--brand-accent); margin-top:8px; }
  .json-row:first-child { margin-top:0; }
  pre { white-space:pre-wrap; font-size:.78rem; margin:6px 0; color:var(--brand-muted); }
</style>
