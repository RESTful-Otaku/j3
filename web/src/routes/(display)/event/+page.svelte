<script lang="ts">
  import { onMount } from 'svelte';
  import { getJson, postJson } from '../../../lib/api';
  import { notifyError, notifySuccess } from '../../../lib/toast';
  import { phoneLimit, phoneRows } from '../../../lib/responsive';

  type Cost = { label: string; amount: number; currency?: string };
  type Config = {
    event: {
      name: string; organiser: string; venue: string; costs: Cost[];
      refreshments: string; parking: string; hotel: { name: string; phone: string }[];
      evening: Record<string, string>; course: Record<string, any>; attendanceRule: string;
    };
    kit: { item: string; note: string }[];
    rules: { name: string; kind: string; ages: string; notes: string; kitPolicy: string; rules: string }[];
    staff: { mat: string; role: string; name: string }[];
    formats: { discipline: string; format: string; knockout: string; third: string; order: string; dualBronze: boolean; retryTies: boolean }[];
  };
  let config: Config | null = null;
  let attendance: { entrantId: string; name: string; attended: boolean; excluded: boolean }[] = [];
  let error = '';
  let tab: 'overview' | 'rules' | 'people' | 'course' = 'overview';
  let announcement = '';
  let sending = false;

  async function loadConfig() {
    error = '';
    // Let the venue pick the active event; never fall back to another event's
    // details (that showed Okami data on unrelated deployments).
    try {
      config = await getJson<Config>('/api/v1/demo/event-config');
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
    // Officials attendance is best-effort; never let it hide rules/kit.
    try {
      attendance = (await getJson<{ attendance: typeof attendance }>('/api/v1/demo/attendance')).attendance ?? [];
    } catch { attendance = []; }
  }
  onMount(() => { void loadConfig(); });

  function ruleData(raw: string) {
    try { return JSON.parse(raw); } catch { return {}; }
  }
  function humanizeKey(key: string): string {
    return String(key)
      .replace(/[_-]+/g, ' ')
      .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
      .replace(/\b\w/g, (c) => c.toUpperCase());
  }
  function humanizeValue(value: unknown): string {
    if (value === null || value === undefined) return '—';
    if (typeof value === 'boolean') return value ? 'Yes' : 'No';
    if (Array.isArray(value)) return value.map(humanizeValue).join(', ');
    if (typeof value === 'object') return Object.entries(value as Record<string, unknown>).map(([k, v]) => `${humanizeKey(k)}: ${humanizeValue(v)}`).join(' · ');
    return String(value).replace(/[_-]+/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  }
  function money(cost: Cost): string {
    const currency = cost.currency || 'GBP';
    try { return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(cost.amount ?? 0); }
    catch { return `${currency} ${cost.amount ?? 0}`; }
  }
  function kitIcon(item: string): string {
    const t = item.toLowerCase();
    if (t.includes('gi')) return '🥋';
    if (t.includes('belt')) return '🥋';
    if (t.includes('mouth') || t.includes('gum')) return '🦷';
    if (t.includes('head')) return '⛑️';
    if (t.includes('shin') || t.includes('pad') || t.includes('instep')) return '🦵';
    if (t.includes('groin')) return '🛡️';
    if (t.includes('licence') || t.includes('license') || t.includes('book')) return '📜';
    if (t.includes('flip') || t.includes('slip')) return '👟';
    if (t.includes('water')) return '💧';
    return '✅';
  }
  async function announce() {
    const text = announcement.trim();
    if (!text || sending) return;
    sending = true;
    try {
      await postJson('/api/v1/demo/announcements', {
        title: text, body: '', channels: 'push', audience: 'all',
      });
      announcement = '';
      notifySuccess('Announcement sent to all connected displays');
    } catch (e) {
      notifyError(e instanceof Error ? e.message : 'Could not send the announcement');
    } finally {
      sending = false;
    }
  }
</script>

<svelte:head><title>J3 · {config?.event.name ?? 'Event configuration'}</title></svelte:head>

<div class="display-shell">
  <header class="display-header" data-guide="event-header">
    <div>
      <div class="event-mark"><span class="crest">J3</span>{config?.event.name ?? 'Tournament configuration'}</div>
      <div class="meta">
        Organiser: {config?.event.organiser || '—'} · {config?.event.venue || 'Venue not set'}
      </div>
    </div>
    <div class="announce">
      <input class="announce-input" placeholder="Announcement to the venue…" bind:value={announcement}
        on:keydown={(e) => { if (e.key === 'Enter') void announce(); }} />
      <button class="btn primary" disabled={!announcement.trim() || sending} on:click={announce}>📣 Announce to venue</button>
    </div>
  </header>

  {#if error}<div class="card" style="border-color:var(--loss); display:flex; gap:12px; align-items:center; justify-content:space-between; flex-wrap:wrap;"><span>{error}</span><button class="btn" on:click={() => void loadConfig()}>Retry</button></div>{/if}
  {#if !config}<div class="placeholder">Loading event configuration…</div>
  {:else}
    <div class="tabs" style="margin-bottom:18px;">
      {#each [['overview','Overview'],['rules','Rules & equipment'],['people','Officials & attendance'],['course','Course & day']] as [id, label]}
        <button class="tab" class:active={tab === id} on:click={() => (tab = id as typeof tab)}>{label}</button>
      {/each}
    </div>

    {#if tab === 'overview'}
      <div class="grid" style="grid-template-columns:repeat(auto-fit,minmax(260px,1fr));">
        <div class="card slide-in"><div class="eyebrow">Costs (paid in advance)</div><h2>Entry fees</h2>
          {#if (config.event.costs ?? []).length === 0}
            <p class="muted small">No entry fees have been published yet.</p>
          {:else}
            {#each config.event.costs as cost}
              <div class="row"><strong>{cost.label}</strong><span>{money(cost)}</span></div>
            {/each}
          {/if}
        </div>
        <div class="card slide-in"><div class="eyebrow">Venue</div><h2>{config.event.venue || 'Not set'}</h2>
          {#if config.event.parking}<p class="muted small">{config.event.parking}</p>{/if}
          {#if (config.event.hotel ?? []).length > 0}
            <h3 style="margin-top:12px;">Hotels</h3>
            {#each config.event.hotel as hotel}<div class="row"><strong>{hotel.name}</strong><span>{hotel.phone}</span></div>{/each}
          {/if}
          {#if config.event.evening?.time || config.event.evening?.venue}
            <div class="stat small" style="margin-top:12px;">Evening {config.event.evening?.time ?? '—'} · {config.event.evening?.venue ?? '—'}</div>
          {/if}
        </div>
        <div class="card slide-in"><div class="eyebrow">Refreshments</div><h2>Food & drink</h2>
          <p class="muted">{config.event.refreshments || 'No refreshment policy has been published yet.'}</p>
        </div>
      </div>
    {:else if tab === 'rules'}
      <div class="card slide-in" style="margin-bottom:18px;">
        <div class="eyebrow">Progression & fairness</div><h2>Competition formats</h2>
        {#if (config.formats ?? []).length === 0}
          <p class="muted small">No competition formats have been configured for this event.</p>
        {:else}
          <div>
            <table style="width:100%; border-collapse:collapse; margin-top:10px; font-size:.86rem;">
              <thead><tr class="muted small" style="text-align:left;"><th>Discipline</th><th>Format</th><th>Next stage</th><th>Third place</th><th>Order</th></tr></thead>
              <tbody use:phoneRows={5}>
                {#each config.formats as format, i (format.discipline || format.format || `format-${i}`)}
                  <tr style="border-top:1px solid var(--brand-border);">
                    <td>{humanizeValue(format.discipline ?? '')}</td><td>{humanizeValue(format.format ?? '')}</td><td>{humanizeValue(format.knockout ?? '')}</td>
                    <td>{humanizeValue(format.third ?? '')}{format.dualBronze ? ' · dual bronze' : ''}{format.retryTies ? ' · retry ties' : ''}</td>
                    <td>{humanizeValue(format.order ?? '')}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
      <div class="grid" use:phoneLimit={5} style="grid-template-columns:repeat(auto-fit,minmax(280px,1fr));">
        <div class="card slide-in"><div class="eyebrow">Required kit</div><h2>Equipment</h2>
          {#if (config.kit ?? []).length === 0}
            <p class="muted small">No equipment requirements have been published yet.</p>
          {:else}
            {#each config.kit as item, i (item.item + `-${i}`)}
              <div class="kit-row"><span class="kit-icon">{kitIcon(item.item ?? '')}</span><span class="kit-text"><strong>{item.item ?? ''}</strong><span class="muted small">{item.note ?? ''}</span></span></div>
            {/each}
          {/if}
        </div>
        {#each (config.rules ?? []) as rule, i (rule.name || rule.kind || `rule-${i}`)}
          <div class="card slide-in">
            <div class="eyebrow">{humanizeValue(rule.kind ?? '')} · {rule.ages ?? ''}</div><h2>{rule.name ?? ''}</h2>
            {#if rule.notes}<p class="muted small">{rule.notes}</p>{/if}
            {#if rule.kitPolicy}<p class="muted small"><strong>Kit:</strong> {rule.kitPolicy}</p>{/if}
            <div class="stat small" style="margin-top:10px;">
              {#each Object.entries(ruleData((rule.rules ?? '{}'))) as [key, value]}
                <div><strong>{humanizeKey(key)}</strong>: {humanizeValue(value)}</div>
              {/each}
            </div>
          </div>
        {/each}
      </div>
    {:else if tab === 'people'}
      <div class="grid" style="grid-template-columns:repeat(auto-fit,minmax(280px,1fr));">
        <div class="card slide-in"><div class="eyebrow">Mat staffing</div><h2>Officials per mat</h2>
          {#if (config.staff ?? []).length === 0}
            <p class="muted small">No officials have been assigned to mats yet.</p>
          {:else}
            {#each config.staff as member, i (member.mat + member.role + `-${i}`)}
              <div class="row"><strong>{member.mat ?? ''}</strong><span>{humanizeKey(member.role ?? '')} · {member.name ?? ''}</span></div>
            {/each}
          {/if}
        </div>
        <div class="card slide-in"><div class="eyebrow">Course rule</div><h2>Eligibility</h2>
          <p class="muted">{config.event.attendanceRule || 'No attendance rule has been set.'}</p>
        </div>
        <div class="card slide-in"><div class="eyebrow">Attendance</div><h2>Morning course</h2>
          {#if (attendance ?? []).length === 0}
            <p class="muted small">No course attendance has been recorded yet.</p>
          {:else}
            <p class="muted small">{attendance.filter((item) => item.attended).length} attended · {attendance.filter((item) => item.excluded).length} excluded</p>
            <div style="max-height:300px; overflow:auto; margin-top:10px;">
              {#each attendance.filter((item) => item.excluded) as item, i (item.entrantId || `att-${i}`)}
                <div class="row"><strong>{item.name}</strong><span class="badge spectator">excluded</span></div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    {:else}
      <div class="card slide-in"><div class="eyebrow">Day structure</div><h2>Morning course</h2>
        {#if config.event.course?.start}<p class="muted">Starts {config.event.course.start}.</p>{/if}
        <p class="muted">Attendance is mandatory to compete in the afternoon.</p>
        {#if Object.entries(config.event.course?.groups ?? {}).length === 0}
          <p class="muted small">No course groups have been published yet.</p>
        {:else}
          {#each Object.entries(config.event.course?.groups ?? {}) as [index, group]}<div class="stat small" style="margin-top:8px;">{group}</div>{/each}
        {/if}
        <h3 style="margin-top:18px;">Younger students (6-10)</h3>
        <p class="muted small">Dojo fitness challenges devised by sensei and organisers, with certificates and medals awarded during the course.</p>
      </div>
    {/if}
  {/if}
</div>

<style>
  .row { display:flex; justify-content:space-between; gap:12px; padding:8px 0; border-top:1px solid var(--brand-border); font-size:.9rem; }
  .announce { display:flex; gap:8px; flex-wrap:wrap; justify-content:flex-end; }
  .announce-input { min-width:min(320px, 70vw); padding:10px 12px; border-radius:0; background:var(--brand-surface-3); border:1px solid var(--brand-border); color:var(--brand-ink); }
  @media (max-width: 700px) { .announce { width:100%; } .announce-input { flex:1; min-width:0; } }
</style>
