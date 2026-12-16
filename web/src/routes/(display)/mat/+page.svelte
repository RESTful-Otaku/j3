<script lang="ts">
  import { onMount } from 'svelte';
  import { api, livePoll, type DemoFight, type EventDisplayInfo, type FightState } from '../../../lib/api';
  import { notifySuccess, notifyError } from '../../../lib/toast';
  import { guideAction } from '../../../lib/guide';
  import ConfirmDialog from '../../../lib/components/ConfirmDialog.svelte';
  import { onLiveChange, subscribeLive } from '../../../lib/live-updates';
  import { cornerConfig } from '../../../lib/event-brand';

  let event: EventDisplayInfo | null = null;
  let fights: DemoFight[] = [];
  let selectedMat = 'Mat 1';
  let state: FightState | null = null;
  type Outcome = 'win_red' | 'win_blue' | 'draw';
  let confirmOpen = false;
  let outcome: Outcome = 'win_red';
  $: outcomeLabels = {
    win_red: `${$cornerConfig.red.label} wins`,
    win_blue: `${$cornerConfig.blue.label} wins`,
    draw: 'Draw',
  } as Record<Outcome, string>;

  async function loadState(id: string) {
    try { state = await api.fightState(id); } catch { state = null; }
  }
  // Default to something worth watching: a live contest, then the next up.
  function pickFight(list: DemoFight[]): string {
    const onMat = list.filter((fight) => fight.mat === selectedMat);
    return (onMat.find((fight) => fight.state === 'live')
      ?? onMat.find((fight) => fight.state === 'pending')
      ?? onMat[0] ?? list[0])?.id ?? '';
  }
  onMount(() => {
    const stopEvent = livePoll(api.event, 10000, (data) => (event = data));
    const stopFights = livePoll(api.fights, 3000, (data) => {
      fights = data.fights;
      if (!selected) selected = pickFight(data.fights);
    });
    const stopStream = subscribeLive((message) => {
      if (message.payload && message.payload.fightId === selected) state = message.payload;
    });
    const stopLive = onLiveChange(['fights', 'officials'], () => {
      void api.fights().then((data) => {
        fights = data.fights;
        if (!selected) selected = pickFight(data.fights);
      }).catch(() => {});
    });
    return () => { stopEvent(); stopFights(); stopStream(); stopLive(); };
  });

  let selected = '';
  $: matFights = fights.filter((fight) => fight.mat === selectedMat);
  $: selectedFight = fights.find((fight) => fight.id === selected);
  $: if (selected && !state) { void loadState(selected); }

  async function act(fn: () => Promise<FightState>, label: string, guideKey?: string) {
    try {
      state = await fn();
      notifySuccess(label);
      if (guideKey) guideAction(guideKey);
    } catch (error) { notifyError(error instanceof Error ? error.message : label); }
  }
  async function score(corner: 'red' | 'blue', points: number) {
    if (!selected) return;
    await act(
      () => api.fightEvent(selected, { corner, points, kind: 'score', technique: 'Score' }),
      `+${points} ${corner}`, 'score-added',
    );
  }
  async function penalty(corner: 'red' | 'blue') {
    if (!selected) return;
    // Same penalty value as the official console: the server stores what the
    // client sends for penalties, so omitting points recorded 0 here vs -1 there.
    await act(() => api.fightEvent(selected, { corner, kind: 'penalty', card: 'yellow', points: -1 }), 'Penalty recorded');
  }
  async function hold(corner: 'red' | 'blue') {
    if (!selected) return;
    await act(() => api.startHold(selected, corner, 20), 'Hold timer started');
  }
  async function submit() {
    if (!selected) return;
    await act(() => api.submitFight(selected, outcome), 'Result submitted', 'result-submitted');
    confirmOpen = false;
  }
</script>

<svelte:head><title>J3 · Mat scorekeeper</title></svelte:head>

<div class="display-shell">
  <header class="display-header">
    <div><div class="event-mark"><span class="crest">J3</span>Mat control</div>
      <div class="meta">Scorekeeper & timekeeper · authoritative board</div></div>
    <div style="display:flex; gap:8px; flex-wrap:wrap;">
      {#each event?.mats ?? [] as mat}
        <button class="tab" class:active={selectedMat === mat} on:click={() => { selectedMat = mat; selected = ''; state = null; }}>{mat}</button>
      {/each}
    </div>
  </header>

  <div class="card">
    <div class="section-title" style="margin-top:0;">
      <h2>{selectedMat} · contest queue</h2>
      <span class="pill">{matFights.length} contests</span>
    </div>
    <div class="tabs">
      {#each matFights as fight (fight.id)}
        <button class="tab" data-guide="mat-contest-select" class:active={selected === fight.id} on:click={() => { selected = fight.id; guideAction('fight-selected'); void loadState(fight.id); }}>
          {fight.red.name} vs {fight.blue.name} · {fight.state}
        </button>
      {/each}
    </div>
  </div>

  {#if selectedFight && state}
    <div class="card" style="margin-top:18px;">
      <div class="eyebrow">{selectedFight.round} · {selectedFight.category}</div>
      <h2>{selectedFight.red.name} <span class="muted">vs</span> {selectedFight.blue.name}</h2>
      <div class="score-row">
        <div><span class="corner-label red">{$cornerConfig.red.label} · {selectedFight.red.belt}</span><div class="big-score">{state.redScore}</div></div>
        <div style="text-align:center;">
          <div class="clock" class:paused={!state.running}>{String(Math.floor(state.seconds / 60)).padStart(2,'0')}:{String(state.seconds % 60).padStart(2,'0')}</div>
          {#if state.holdSeconds > 0}<div class="hold-badge">HOLD · {state.holdCorner} · {state.holdSeconds}s</div>{/if}
          <div class="muted small">Round {state.round} · {state.running ? 'running' : 'paused'}</div>
        </div>
        <div style="text-align:right;"><span class="corner-label blue">{$cornerConfig.blue.label} · {selectedFight.blue.belt}</span><div class="big-score">{state.blueScore}</div></div>
      </div>

      <div class="control-grid">
        <button class="btn primary" data-guide="mat-start" on:click={() => act(() => api.startFight(selected), 'Fight started', 'fight-started')}>▶ Start</button>
        <button class="btn" data-guide="mat-pause" on:click={() => act(() => api.pauseFight(selected), 'Timer paused', 'timer-paused')}>⏸ Pause</button>
        <button class="btn" on:click={() => act(() => api.resumeFight(selected), 'Timer resumed', 'timer-resumed')}>▶ Resume</button>
        <label class="outcome-picker" data-guide="mat-outcome">
          <span>Result</span>
          <select bind:value={outcome} aria-label="Final result">
            {#each Object.entries(outcomeLabels) as [value, label]}
              <option {value}>{label}</option>
            {/each}
          </select>
        </label>
        <button class="btn warn" data-guide="mat-submit" on:click={() => (confirmOpen = true)}>✓ Submit result</button>
      </div>
      <div class="control-grid" data-guide="mat-scores">
        {#each [1, 2, 3, 4] as points}
          <button class="btn" on:click={() => score('red', points)}>{$cornerConfig.red.label} +{points}</button>
        {/each}
        {#each [1, 2, 3, 4] as points}
          <button class="btn" on:click={() => score('blue', points)}>{$cornerConfig.blue.label} +{points}</button>
        {/each}
      </div>
      <div class="control-grid">
        <button class="btn" on:click={() => penalty('red')}>🟨 Red foul</button>
        <button class="btn" on:click={() => penalty('blue')}>🟨 Blue foul</button>
        <button class="btn" on:click={() => hold('red')}>⏱ Red hold</button>
        <button class="btn" on:click={() => hold('blue')}>⏱ Blue hold</button>
        <button class="btn" on:click={() => act(() => api.undoFightEvent(selected), 'Last event undone')}>↶ Undo</button>
      </div>
    </div>
  {:else}
    <div class="placeholder" style="margin-top:18px;">Choose a contest to control this mat.</div>
  {/if}
</div>

<ConfirmDialog
  bind:open={confirmOpen}
  title="Submit final result?"
  message={`Result: ${outcomeLabels[outcome]}. This locks the contest, publishes it to every display and records the decision in the audit trail.`}
  confirmLabel="Submit result"
  onConfirm={submit}
/>

<style>
  .score-row { display:grid; grid-template-columns:1fr 1fr 1fr; align-items:center; gap:18px; margin:18px 0; }
  .corner-label { font-weight:800; font-size:1.2rem; }
  .corner-label.red { color:var(--red-corner); }
  .corner-label.blue { color:var(--blue-corner); text-shadow:0 1px 3px rgba(15,23,42,.55); }
  .big-score { font-family:var(--font-display); font-size:clamp(3rem,8vw,7rem); font-weight:800; }
  .clock { font-family:var(--font-display); font-size:clamp(4rem,14vw,7rem); font-weight:900; }
  .clock.paused { color:var(--draw); animation:pulse 1s infinite alternate; }
  .hold-badge { color:#fff; background:var(--brand-accent); border-radius:10px; padding:6px 10px; font-weight:800; }
  .control-grid { display:flex; gap:8px; flex-wrap:wrap; margin-top:12px; }
  .outcome-picker { display:flex; align-items:center; gap:8px; padding:0 10px; border-radius:10px; background:var(--brand-surface-3); border:1px solid var(--brand-border); font-size:.82rem; font-weight:800; }
  .outcome-picker select { background:transparent; color:var(--brand-ink); border:0; padding:9px 4px; font:inherit; cursor:pointer; }
  @keyframes pulse { from { opacity:1; } to { opacity:.5; } }
  @media (max-width: 700px) {
    .score-row { grid-template-columns:1fr 1fr; gap:8px 10px; margin:12px 0; }
    .score-row > :nth-child(2) {
      grid-column:1 / -1; grid-row:1; display:flex; align-items:center;
      justify-content:center; gap:10px;
    }
    .corner-label { font-size:.86rem; line-height:1.2; overflow-wrap:anywhere; }
    .big-score { font-size:2.4rem; }
    .clock { font-size:clamp(3rem,12vw,5rem); }
    .hold-badge { font-size:.74rem; padding:4px 8px; }
    .control-grid { display:grid; grid-template-columns:repeat(2, minmax(0,1fr)); }
    .control-grid .btn { white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
    .outcome-picker { grid-column:1 / -1; justify-content:space-between; }
    .tabs .tab { max-width:min(86vw, 320px); }
  }
</style>
