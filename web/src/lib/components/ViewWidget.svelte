<script lang="ts">
  import { onMount } from 'svelte';
  import {
    api, livePoll, broadcastPA,
    type DemoFight, type FightState, type StandingRow, type AuditEntry,
    type KataPerformance, type PoolView, type BracketStage, type MedalRow,
  } from '../api';
  import { onLiveChange, subscribeLive } from '../live-updates';

  export let type = 'clock';
  export let title = '';
  export let span: 1 | 2 | 3 = 1;
  export let fontScale = 1;
  /** Scale content to the container (builder preview). Off on auto-height walls. */
  export let fit = false;
  let host: HTMLElement;
  let fitScale = 1;

  // Container-driven typography: a widget resized to 2x3 should look like a
  // 2x3 widget, not a small one with empty space. The geometric mean of the
  // width and height ratios keeps both axes meaningful; the range stops text
  // from becoming unreadably small or comically large.
  function observeFit(node: HTMLElement): () => void {
    if (!fit || typeof ResizeObserver === 'undefined') return () => {};
    const BASE_WIDTH = 280;
    const BASE_HEIGHT = 160;
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry.contentRect;
      if (!width || !height) return;
      const ratio = Math.sqrt((width / BASE_WIDTH) * (height / BASE_HEIGHT));
      fitScale = Math.max(0.85, Math.min(2.4, Math.round(ratio * 20) / 20));
    });
    observer.observe(node);
    return () => observer.disconnect();
  }
  $: effectiveFit = fit ? fitScale : 1;

  let fights: DemoFight[] = [];
  let state: FightState | null = null;
  let standings: StandingRow[] = [];
  let medals: MedalRow[] = [];
  let audit: AuditEntry[] = [];
  let kata: KataPerformance[] = [];
  let pools: PoolView[] = [];
  let stages: BracketStage[] = [];
  let stats: { topMoves: Record<string, number>; clubMedals: Record<string, number> } | null = null;
  let eventName = '';
  let now = new Date();

  const labels: Record<string, string> = {
    scoreboard: '🥊 Live scoreboard', upcoming: '📋 Up next', standings: '🏆 Standings',
    brackets: '🌳 Bracket', medals: '🥇 Medals', charts: '📊 Charts', clock: '🕒 Clock',
    kata: '🥋 Kata panel', pools: '🧩 Fight pools', pa: '📣 Announcer', details: '📋 Event', audit: '📜 Audit',
  };

  onMount(() => {
    const stopFit = host ? observeFit(host) : () => {};
    // Only subscribe to the data this widget actually renders.
    const stops: (() => void)[] = [];
    if (type === 'scoreboard' || type === 'upcoming') stops.push(livePoll(api.fights, 3000, (data) => (fights = data.fights)));
    if (type === 'standings') stops.push(livePoll(api.standings, 5000, (data) => (standings = data.standings)));
    if (type === 'medals') stops.push(livePoll(api.medals, 5000, (data) => (medals = data.medals)));
    if (type === 'kata') stops.push(livePoll(api.kata, 5000, (data) => (kata = data.performances)));
    if (type === 'pools') stops.push(livePoll(api.pools, 5000, (data) => (pools = data.pools)));
    if (type === 'brackets') stops.push(livePoll(api.bracketStages, 5000, (data) => (stages = data.stages)));
    if (type === 'charts') stops.push(livePoll(api.stats, 8000, (data) => (stats = data)));
    if (type === 'audit') stops.push(livePoll(api.audit, 8000, (data) => (audit = data.entries)));
    if (type === 'details') stops.push(livePoll(api.event, 10000, (data) => (eventName = data.name)));
    const stopStream = type === 'scoreboard'
      ? subscribeLive((message) => { if (message.payload) state = message.payload; })
      : () => {};
    const clock = type === 'clock' ? setInterval(() => (now = new Date()), 1000) : null;
    const stopLive = onLiveChange(['fights', 'brackets', 'standings', 'kata', 'medals', 'officials', 'schedule'], () => {
      if (type === 'scoreboard' || type === 'upcoming') void api.fights().then((data) => (fights = data.fights)).catch(() => {});
      if (type === 'standings') void api.standings().then((data) => (standings = data.standings)).catch(() => {});
      if (type === 'medals') void api.medals().then((data) => (medals = data.medals)).catch(() => {});
      if (type === 'kata') void api.kata().then((data) => (kata = data.performances)).catch(() => {});
      if (type === 'pools') void api.pools().then((data) => (pools = data.pools)).catch(() => {});
      if (type === 'brackets') void api.bracketStages().then((data) => (stages = data.stages)).catch(() => {});
      if (type === 'charts') void api.stats().then((data) => (stats = data)).catch(() => {});
      if (type === 'audit') void api.audit().then((data) => (audit = data.entries)).catch(() => {});
    });
    return () => { stopFit(); stops.forEach((stop) => stop()); stopStream(); stopLive(); if (clock) clearInterval(clock); };
  });

  $: liveFight = fights.find((fight) => fight.state === 'live') ?? fights[0];
  $: upcoming = fights.filter((fight) => fight.state === 'pending').slice(0, 5);
  $: heading = title || labels[type] || type;
  $: moveRows = stats ? Object.entries(stats.topMoves).sort((a, b) => b[1] - a[1]).slice(0, 4) : [];
  $: clubRows = stats ? Object.entries(stats.clubMedals).sort((a, b) => b[1] - a[1]).slice(0, 4) : [];
</script>

<section bind:this={host} class="widget" data-widget-type={type} class:wide={span === 2} class:extra={span === 3}
  style="--widget-font-scale:{fontScale}; --fit:{effectiveFit};">
  <div class="eyebrow">{heading}</div>

  {#if type === 'clock'}
    <div class="big-clock">{now.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}</div>
    <div class="muted small">{now.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' })}</div>
  {:else if type === 'scoreboard'}
    {#if liveFight}
      <div class="score-line"><strong>{liveFight.red.name}</strong><span class="score">{state?.redScore ?? 0}</span><span class="muted">vs</span><span class="score">{state?.blueScore ?? 0}</span><strong>{liveFight.blue.name}</strong></div>
      <div class="muted small">{liveFight.mat} · {liveFight.category} · {state?.running ? 'live' : 'paused'}</div>
    {:else}<span class="muted small">No contests yet.</span>{/if}
  {:else if type === 'upcoming'}
    {#each upcoming as fight (fight.id)}<div class="row"><strong>{fight.red.name}</strong> vs <strong>{fight.blue.name}</strong><span class="muted small">{fight.mat}</span></div>{/each}
  {:else if type === 'standings'}
    {#each standings.slice(0, 5) as row, i (row.fighterId)}<div class="row"><span>{i + 1}. <strong>{row.name}</strong></span><span class="muted small">{row.points} pts</span></div>{/each}
  {:else if type === 'brackets'}
    <div class="chips">{#each stages as stage (stage.id)}<span class="chip">{stage.name}</span>{/each}</div>
    <div class="muted small">{stages.reduce((sum, stage) => sum + stage.slots.length, 0)} slots across {stages.length} rounds</div>
  {:else if type === 'medals'}
    <div class="chips">
      {#each medals as medal (medal.id)}<span class="medal-dot" style="background:{medal.clubColour}" title={medal.name}>{medal.kind === 'gold' ? '🥇' : medal.kind === 'silver' ? '🥈' : '🥉'}</span>{/each}
    </div>
    <div class="muted small">{medals.length} medals awarded</div>
  {:else if type === 'charts'}
    {#each moveRows as [name, value] (name)}<div class="bar-row"><span>{name}</span><div class="bar"><div class="bar-fill" style="width:{Math.min(100, value * 8)}%"></div></div><strong>{value}</strong></div>{/each}
    <div class="muted small" style="margin-top:8px;">Clubs: {clubRows.map(([name, value]) => `${name} ${value}`).join(' · ')}</div>
  {:else if type === 'kata'}
    {#each kata.slice(0, 5) as performance (performance.id)}<div class="row"><strong>{performance.name}</strong><span class="muted small">{performance.kataName} · {performance.total.toFixed(2)}</span></div>{/each}
  {:else if type === 'pools'}
    <div class="chips">{#each pools as pool (pool.id)}<span class="chip">{pool.name} · {pool.members.length}</span>{/each}</div>
  {:else if type === 'pa'}
    <div class="action-row">
      <button class="btn" on:click={() => broadcastPA('Competitors to the mat — prepare to fight')}>Call to mat</button>
      <button class="btn" on:click={() => broadcastPA('Medal ceremony at the podium')}>Podium call</button>
    </div>
  {:else if type === 'details'}
    <strong>{eventName || 'Tournament'}</strong>
    <div class="muted small">Rules, requirements and venue details are published on the details screen.</div>
    <a class="btn" href="/details">Open details</a>
  {:else if type === 'audit'}
    {#each audit.slice(0, 5) as entry (entry.id)}<div class="row"><span class="muted small">{entry.action}</span><span class="muted small">{entry.actorRole}</span></div>{/each}
  {/if}
</section>

<style>
  /* em-based type inside the widget so the builder's text scale works. */
  .widget {
    font-size:calc(1rem * var(--widget-font-scale, 1) * var(--fit, 1));
    padding:.9em; border-radius:14px; background:var(--brand-surface-2);
    border:1px solid var(--brand-border); box-shadow:var(--brand-shadow);
    min-height:0; height:100%; overflow:auto;
    display:flex; flex-direction:column; gap:.35em; justify-content:flex-start;
  }
  .widget[data-widget-type='clock'], .widget[data-widget-type='scoreboard'], .widget[data-widget-type='pa'] { justify-content:center; }
  .widget.wide { grid-column:span 2; }
  .widget.extra { grid-column:span 3; }
  .big-clock { font-family:var(--font-display); font-size:clamp(2.4em,7vw,5.2em); font-weight:800; color:var(--brand-accent); line-height:1.1; }
  .score-line { display:flex; align-items:center; justify-content:space-between; gap:10px; flex-wrap:wrap; margin-bottom:8px; }
  .score { font-family:var(--font-display); font-size:2em; font-weight:800; color:var(--brand-primary); }
  .row { display:flex; justify-content:space-between; gap:10px; padding:6px 0; border-top:1px solid var(--brand-border); font-size:.88em; }
  .chips { display:flex; gap:6px; flex-wrap:wrap; margin-bottom:8px; }
  .chip { padding:5px 9px; border-radius:999px; background:var(--brand-surface-3); font-size:.74em; }
  .medal-dot { width:34px; height:34px; border-radius:50%; display:grid; place-items:center; }
  .bar-row { display:grid; grid-template-columns:90px 1fr 28px; align-items:center; gap:8px; font-size:.8em; margin-top:6px; }
  .bar { height:10px; border-radius:999px; background:var(--brand-surface-3); overflow:hidden; }
  .bar-fill { height:100%; background:var(--brand-primary); border-radius:999px; }
  @media (max-width: 700px) {
    .widget { padding:13px 14px; }
    .score-line { gap:6px; flex-wrap:nowrap; }
    .score-line strong, .row > span { min-width:0; overflow-wrap:anywhere; font-size:.88em; }
    .score { font-size:1.6em; flex:none; }
    .bar-row { grid-template-columns:70px 1fr 26px; }
  }
</style>
