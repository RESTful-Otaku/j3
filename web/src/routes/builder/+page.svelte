<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { goto } from '$app/navigation';
  import ViewWidget from '../../lib/components/ViewWidget.svelte';
  import { notifySuccess, notifyWarning } from '../../lib/toast';
  import { guideAction } from '../../lib/guide';
  import {
    WIDGET_DEFAULT_SIZES, WIDGET_PALETTE, clampFontScale, clampSize, insertionIndex,
    loadViews, saveViews, sizeFromDelta,
    type SavedView, type ViewWidgetConfig, type WidgetSize, type WidgetType,
  } from '../../lib/view-types';

  type DragState = {
    kind: 'palette' | 'reorder';
    pointerId: number;
    type?: WidgetType;
    id?: string;
    from: number;
    startX: number;
    startY: number;
    x: number;
    y: number;
    moved: boolean;
    dropIndex: number;
  };
  type SizeAxis = 'x' | 'y' | 'xy';
  type SizingState = {
    pointerId: number;
    id: string;
    axis: SizeAxis;
    label: string;
    startX: number;
    startY: number;
    x: number;
    y: number;
    startSpan: WidgetSize;
    startRows: WidgetSize;
    span: WidgetSize;
    rows: WidgetSize;
  };
  type Ghost = { x: number; y: number; label: string; detail: string };
  type Rect = { x: number; y: number; width: number; height: number };

  const MIN_COLUMN = 240;
  const GAP = 14;

  let widgets: ViewWidgetConfig[] = [];
  let views: SavedView[] = [];
  let name = '';
  let canvasEl: HTMLDivElement;
  let drag: DragState | null = null;
  let sizing: SizingState | null = null;
  let suppressPaletteClick = false;
  let reduceMotion = false;
  let dense = false;
  let gridColumns = 3;
  let previewScale = 1;
  let dragRects: Rect[] = [];
  let dragBase: ViewWidgetConfig[] | null = null;
  let expandedControls: string | null = null;

  onMount(() => {
    reduceMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
    init();
    // Autoresizing: spans are clamped to the number of tracks the canvas
    // actually has, so a 3-wide widget in a 2-column view never overflows.
    if (typeof ResizeObserver === 'undefined' || !canvasEl) return;
    const observer = new ResizeObserver((entries) => {
      const width = entries[0]?.contentRect.width ?? 0;
      if (!width) return;
      gridColumns = Math.max(1, Math.min(3, Math.floor((width + GAP) / (MIN_COLUMN + GAP))));
    });
    observer.observe(canvasEl);
    return () => observer.disconnect();
  });

  function init() {
    views = loadViews();
    if (widgets.length === 0 && views.length > 0) widgets = structuredClone(views[0].widgets);
  }

  const uid = () => Math.random().toString(36).slice(2, 9);
  const sizeLabel = (size: WidgetSize) => (size === 3 ? 'L' : size === 2 ? 'M' : 'S');
  const paletteLabel = (type?: WidgetType) => WIDGET_PALETTE.find((item) => item.type === type)?.label ?? 'Widget';
  const paletteIndex = (type: WidgetType) => {
    const found = WIDGET_PALETTE.findIndex((item) => item.type === type);
    return found === -1 ? WIDGET_PALETTE.length : found;
  };
  const widgetLabel = (id?: string) => {
    const widget = widgets.find((item) => item.id === id);
    return widget ? paletteLabel(widget.type) : 'Widget';
  };
  const previewSpan = (widget: ViewWidgetConfig) => (sizing?.id === widget.id ? sizing.span : widget.span);
  const previewRows = (widget: ViewWidgetConfig) => (sizing?.id === widget.id ? sizing.rows : widget.rows);
  const effectiveSpan = (widget: ViewWidgetConfig) => Math.min(previewSpan(widget), gridColumns) as WidgetSize;
  const fontScaleOf = (widget: ViewWidgetConfig) => clampFontScale((widget.fontScale ?? 1) * previewScale);
  const autoSized = (widget: ViewWidgetConfig): ViewWidgetConfig => {
    const preset = WIDGET_DEFAULT_SIZES[widget.type] ?? { span: 1 as WidgetSize, rows: 1 as WidgetSize };
    return { ...widget, span: Math.min(preset.span, gridColumns) as WidgetSize, rows: preset.rows };
  };

  $: ghost = ((): Ghost | null => {
    if (drag) {
      const label = drag.type ? paletteLabel(drag.type) : widgetLabel(drag.id);
      return {
        x: drag.x, y: drag.y, label,
        detail: drag.moved ? `Drop at position ${drag.dropIndex + 1}` : 'Drag to place',
      };
    }
    if (sizing) {
      return {
        x: sizing.x, y: sizing.y, label: sizing.label,
        detail: `${sizeLabel(sizing.span)} · ${sizing.rows} row${sizing.rows === 1 ? '' : 's'}`,
      };
    }
    return null;
  })();

  function addWidget(type: WidgetType) {
    void withSnap(() => { widgets = [...widgets, autoSized({ id: uid(), type, span: 1, rows: 1 })]; });
  }
  function insertWidgetAt(type: WidgetType, index: number) {
    const list = [...widgets];
    list.splice(Math.max(0, Math.min(index, list.length)), 0, autoSized({ id: uid(), type, span: 1, rows: 1 }));
    widgets = list;
  }
  function removeWidget(id: string) {
    if (expandedControls === id) expandedControls = null;
    void withSnap(() => { widgets = widgets.filter((widget) => widget.id !== id); });
  }
  function duplicateWidget(widget: ViewWidgetConfig) {
    const index = widgets.findIndex((item) => item.id === widget.id);
    if (index === -1) return;
    const list = [...widgets];
    list.splice(index + 1, 0, { ...widget, id: uid(), fontScale: widget.fontScale ?? 1 });
    void withSnap(() => { widgets = list; });
  }
  function resize(id: string, span: WidgetSize) {
    widgets = widgets.map((widget) => (widget.id === id ? { ...widget, span } : widget));
  }
  function resizeHeight(id: string, rows: WidgetSize) {
    widgets = widgets.map((widget) => (widget.id === id ? { ...widget, rows } : widget));
  }
  function applySize(id: string, span: WidgetSize, rows: WidgetSize) {
    widgets = widgets.map((widget) => (widget.id === id ? { ...widget, span, rows } : widget));
  }
  function autoSize(widget: ViewWidgetConfig) {
    void withSnap(() => {
      widgets = widgets.map((item) => (item.id === widget.id ? autoSized(item) : item));
    });
  }
  function autoSizeAll() {
    void withSnap(() => { widgets = widgets.map(autoSized); });
  }
  function tidy() {
    void withSnap(() => {
      widgets = widgets
        .map(autoSized)
        .sort((a, b) => paletteIndex(a.type) - paletteIndex(b.type));
    });
  }
  function shuffle() {
    void withSnap(() => {
      const list = [...widgets];
      for (let i = list.length - 1; i > 0; i -= 1) {
        const j = Math.floor(Math.random() * (i + 1));
        [list[i], list[j]] = [list[j], list[i]];
      }
      widgets = list;
    });
  }
  function setFontScale(id: string, delta: number) {
    widgets = widgets.map((widget) => (widget.id === id
      ? { ...widget, fontScale: clampFontScale((widget.fontScale ?? 1) + delta) }
      : widget));
  }
  function resetFontScale(id: string) {
    widgets = widgets.map((widget) => (widget.id === id ? { ...widget, fontScale: 1 } : widget));
  }
  function toggleControls(id: string) {
    expandedControls = expandedControls === id ? null : id;
  }

  function reordered(list: ViewWidgetConfig[], from: number, to: number): ViewWidgetConfig[] {
    if (from === to || from < 0 || to < 0 || from >= list.length) return list;
    const next = [...list];
    const [item] = next.splice(from, 1);
    next.splice(Math.max(0, Math.min(to, next.length)), 0, item);
    return next;
  }
  function move(from: number, to: number) {
    void withSnap(() => { widgets = reordered(widgets, from, to); });
  }

  function gridMetrics() {
    if (!canvasEl) return { column: MIN_COLUMN, row: 130, gapX: GAP, gapY: GAP };
    const styles = getComputedStyle(canvasEl);
    const positive = (value: string) => Number.parseFloat(value) || 0;
    const columns = styles.gridTemplateColumns.split(' ').map(positive).filter((value) => value > 0);
    const rows = styles.gridTemplateRows.split(' ').map(positive).filter((value) => value > 0);
    return {
      column: columns[0] || MIN_COLUMN,
      row: rows[0] || 130,
      gapX: positive(styles.columnGap) || GAP,
      gapY: positive(styles.rowGap) || GAP,
    };
  }

  function itemRects(): Rect[] {
    if (!canvasEl) return [];
    return Array.from(canvasEl.querySelectorAll<HTMLElement>('[data-widget-id]')).map((element) => {
      const rect = element.getBoundingClientRect();
      return { x: rect.left, y: rect.top, width: rect.width, height: rect.height };
    });
  }

  function snapshotRects() {
    if (!canvasEl) return new Map<string, DOMRect>();
    return new Map(
      Array.from(canvasEl.querySelectorAll<HTMLElement>('[data-widget-id]'))
        .map((element) => [element.dataset.widgetId ?? '', element.getBoundingClientRect()] as const)
        .filter(([id]) => Boolean(id)),
    );
  }

  // FLIP animation for every structural change (add/remove/reorder/shuffle/
  // tidy/resize commit), respecting reduced motion.
  async function withSnap(mutate: () => void) {
    const before = snapshotRects();
    mutate();
    await tick();
    if (reduceMotion) return;
    before.forEach((rect, id) => {
      const element = canvasEl?.querySelector<HTMLElement>(`[data-widget-id="${id}"]`);
      if (!element) return;
      const next = element.getBoundingClientRect();
      const dx = rect.left - next.left;
      const dy = rect.top - next.top;
      const sx = next.width ? rect.width / next.width : 1;
      const sy = next.height ? rect.height / next.height : 1;
      if (Math.abs(dx) < 2 && Math.abs(dy) < 2 && Math.abs(sx - 1) < 0.02 && Math.abs(sy - 1) < 0.02) return;
      element.animate(
        [
          { transform: `translate(${dx}px, ${dy}px) scale(${sx}, ${sy})` },
          { transform: 'none' },
        ],
        { duration: 260, easing: 'cubic-bezier(.16,1,.3,1)' },
      );
    });
  }

  function beginPalette(event: PointerEvent, type: WidgetType) {
    if (event.button !== 0) return;
    dragRects = itemRects();
    drag = {
      kind: 'palette', pointerId: event.pointerId, type, from: -1,
      startX: event.clientX, startY: event.clientY, x: event.clientX, y: event.clientY,
      moved: false, dropIndex: widgets.length,
    };
  }

  function beginReorder(event: PointerEvent, index: number, id: string) {
    if (event.button !== 0) return;
    event.preventDefault();
    event.stopPropagation();
    // Geometry is captured once: the list reorders live under the pointer, so
    // recomputing from the moving DOM would oscillate.
    dragRects = itemRects();
    dragBase = [...widgets];
    drag = {
      kind: 'reorder', pointerId: event.pointerId, id, from: index,
      startX: event.clientX, startY: event.clientY, x: event.clientX, y: event.clientY,
      moved: false, dropIndex: index,
    };
  }

  function beginResize(event: PointerEvent, widget: ViewWidgetConfig, axis: SizeAxis) {
    if (event.button !== 0) return;
    event.preventDefault();
    event.stopPropagation();
    sizing = {
      pointerId: event.pointerId, id: widget.id, axis,
      label: paletteLabel(widget.type),
      startX: event.clientX, startY: event.clientY, x: event.clientX, y: event.clientY,
      startSpan: widget.span, startRows: widget.rows, span: widget.span, rows: widget.rows,
    };
  }

  function onPointerMove(event: PointerEvent) {
    if (drag && event.pointerId === drag.pointerId) {
      const moved = drag.moved || Math.hypot(event.clientX - drag.startX, event.clientY - drag.startY) > 5;
      const dropIndex = moved
        ? insertionIndex({ x: event.clientX, y: event.clientY }, dragRects)
        : drag.dropIndex;
      drag = { ...drag, x: event.clientX, y: event.clientY, moved, dropIndex };
      if (moved && drag.kind === 'reorder' && dragBase) {
        // Live shuffle: the canvas previews the final order while dragging.
        widgets = reordered(dragBase, drag.from, dropIndex);
      }
      return;
    }
    if (sizing && event.pointerId === sizing.pointerId) {
      const metrics = gridMetrics();
      const span = sizing.axis === 'y'
        ? sizing.startSpan
        : clampSize(Math.min(gridColumns, sizeFromDelta(sizing.startSpan, event.clientX - sizing.startX, metrics.column, metrics.gapX)));
      const rows = sizing.axis === 'x'
        ? sizing.startRows
        : clampSize(sizeFromDelta(sizing.startRows, event.clientY - sizing.startY, metrics.row, metrics.gapY));
      sizing = { ...sizing, x: event.clientX, y: event.clientY, span, rows };
    }
  }

  async function commitDrag(finished: DragState) {
    if (!finished.moved) return;
    suppressPaletteClick = true;
    if (finished.kind === 'palette' && finished.type) {
      await withSnap(() => insertWidgetAt(finished.type!, finished.dropIndex));
    }
    dragRects = [];
    dragBase = null;
    setTimeout(() => (suppressPaletteClick = false), 0);
  }

  function onPointerUp(event: PointerEvent) {
    if (drag && event.pointerId === drag.pointerId) {
      const finished = drag;
      drag = null;
      void commitDrag(finished);
      return;
    }
    if (sizing && event.pointerId === sizing.pointerId) {
      const finished = sizing;
      sizing = null;
      void withSnap(() => applySize(finished.id, finished.span, finished.rows));
    }
  }

  function onPointerCancel(event: PointerEvent) {
    if (drag?.pointerId === event.pointerId) {
      if (drag.kind === 'reorder' && dragBase) widgets = dragBase;
      drag = null;
      dragBase = null;
    }
    if (sizing?.pointerId === event.pointerId) sizing = null;
  }

  function onSizeKey(event: KeyboardEvent, widget: ViewWidgetConfig, axis: SizeAxis) {
    const delta = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0;
    if (!delta) return;
    event.preventDefault();
    if (axis !== 'y') resize(widget.id, clampSize(Math.min(gridColumns, widget.span + delta)));
    if (axis !== 'x') resizeHeight(widget.id, clampSize(widget.rows + delta));
  }

  function onMoveKey(event: KeyboardEvent, index: number) {
    const step = event.key === 'ArrowLeft' ? -1 : event.key === 'ArrowRight' ? 1
      : event.key === 'ArrowUp' ? -gridColumns : event.key === 'ArrowDown' ? gridColumns : 0;
    if (!step) return;
    event.preventDefault();
    move(index, index + step);
  }

  function paletteClick(type: WidgetType) {
    if (suppressPaletteClick) { suppressPaletteClick = false; return; }
    addWidget(type);
  }

  function persist(next: SavedView[]) { views = next; saveViews(next); }
  function save() {
    if (!name.trim()) { notifyWarning('Give the view a name first'); return; }
    persist([
      { name: name.trim(), widgets: structuredClone(widgets), updatedAt: new Date().toLocaleString() },
      ...views.filter((view) => view.name !== name.trim()),
    ]);
    notifySuccess(`View “${name}” saved`);
    guideAction('view-saved');
  }
  function load(view: SavedView) { widgets = structuredClone(view.widgets); name = view.name; }
  function clone(view: SavedView) {
    const copy = { name: `${view.name} copy`, widgets: structuredClone(view.widgets), updatedAt: new Date().toLocaleString() };
    persist([copy, ...views]);
    notifySuccess(`Cloned as “${copy.name}”`);
  }
  function remove(nameToDelete: string) {
    persist(views.filter((view) => view.name !== nameToDelete));
    notifySuccess('View deleted');
  }
  function open(nameToOpen: string) { void goto(`/view?name=${encodeURIComponent(nameToOpen)}`); }
  function openNewTab(nameToOpen: string) {
    window.open(`/view?name=${encodeURIComponent(nameToOpen)}`, '_blank', 'noopener,noreferrer');
  }
</script>

<svelte:window on:pointermove={onPointerMove} on:pointerup={onPointerUp} on:pointercancel={onPointerCancel} />

<svelte:head><title>J3 · View builder</title></svelte:head>

<div class="shell">
  <header class="topbar">
    <div class="brand"><a class="brand-mark" href="/public" aria-label="Public dashboard">J3</a><div><div class="brand-name">View builder</div><div class="brand-sub">Drag, resize, shuffle and save layouts for any screen</div></div></div>
    <div style="display:flex; gap:8px; flex-wrap:wrap;">
      <input class="tab" style="color:var(--brand-ink); cursor:text;" placeholder="View name…" bind:value={name} />
      <button class="btn" on:click={save}>💾 Save view</button>
      <button class="btn primary" on:click={() => openNewTab(name || 'current')}>↗ Open in new tab</button>
    </div>
  </header>

  <div class="grid" style="grid-template-columns: 240px 1fr 260px; align-items:start;">
    <div class="card">
      <div class="eyebrow">Palette</div><h2>Widgets</h2>
      <p class="muted small">Click to add, or drag onto the canvas to choose a position.</p>
      <div style="display:grid; gap:8px; margin-top:12px;">
        {#each WIDGET_PALETTE as item (item.type)}
          <button class="palette" data-widget-type={item.type} aria-label="Add {item.label}"
            on:pointerdown={(event) => beginPalette(event, item.type)}
            on:click={() => paletteClick(item.type)}>
            <span>{item.icon}</span> {item.label}
          </button>
        {/each}
      </div>
    </div>

    <div class="card" data-guide="builder-canvas">
      <div class="section-title" style="margin-top:0;">
        <h2>Canvas</h2><span class="pill">{widgets.length} widget{widgets.length === 1 ? '' : 's'}</span>
      </div>

      <div class="builder-toolbar" role="toolbar" aria-label="Canvas tools">
        <button class="tab" class:active={dense} aria-pressed={dense} on:click={() => (dense = !dense)}
          title="Fill gaps automatically (masonry-style packing)">🧲 Compact</button>
        <button class="tab" on:click={autoSizeAll} title="Pick a sensible size for every widget">⤢ Auto-size</button>
        <button class="tab" on:click={tidy} title="Sort by type and auto-size">🧹 Tidy</button>
        <button class="tab" on:click={shuffle} title="Random order">🎲 Shuffle</button>
        <span class="scale-control" role="group" aria-label="Preview text scale">
          <button class="tab" aria-label="Decrease preview text scale" on:click={() => (previewScale = clampFontScale(previewScale - 0.1))}>A−</button>
          <span class="pill" aria-live="polite">{Math.round(previewScale * 100)}%</span>
          <button class="tab" aria-label="Increase preview text scale" on:click={() => (previewScale = clampFontScale(previewScale + 0.1))}>A+</button>
        </span>
      </div>

      <div
        class="canvas"
        class:dense
        class:dragging={Boolean(drag?.moved)}
        class:resizing={Boolean(sizing)}
        bind:this={canvasEl}
        role={widgets.length ? 'list' : 'group'}
        aria-label="View canvas"
      >
        {#each widgets as widget, index (widget.id)}
          {#if drag?.moved && drag.kind === 'palette' && drag.dropIndex === index}
            <div class="drop-marker" role="listitem" aria-hidden="true"><span>＋</span><small>{drag.type ? paletteLabel(drag.type) : 'Widget'}</small></div>
          {/if}
          <div
            class="canvas-item"
            class:wide={effectiveSpan(widget) === 2}
            class:extra={effectiveSpan(widget) === 3}
            class:tall={previewRows(widget) === 2}
            class:xtall={previewRows(widget) === 3}
            class:dragging={drag?.moved && drag.id === widget.id}
            class:resizing={sizing?.id === widget.id}
            data-widget-id={widget.id}
            data-widget-type={widget.type}
            data-span={effectiveSpan(widget)}
            data-rows={previewRows(widget)}
            role="listitem"
          >
            <div class="widget-controls">
              <button class="drag-handle" aria-label="Drag {paletteLabel(widget.type)} to reorder"
                title="Drag to reorder · arrow keys move it"
                on:pointerdown={(event) => beginReorder(event, index, widget.id)}
                on:keydown={(event) => onMoveKey(event, index)}>⠿</button>
              <span class="pill size-pill" title="Columns × rows" aria-label="{effectiveSpan(widget)} columns by {widget.rows} rows">{effectiveSpan(widget)}×{widget.rows}</span>
              <span class="pill size-pill" aria-label="Text scale {Math.round((widget.fontScale ?? 1) * 100)} percent">{Math.round((widget.fontScale ?? 1) * 100)}%</span>
              <button class="tab" aria-expanded={expandedControls === widget.id}
                aria-label="Advanced options for {paletteLabel(widget.type)}" title="Advanced options"
                on:click={() => toggleControls(widget.id)}>⚙</button>
              <button class="tab danger" aria-label="Remove {paletteLabel(widget.type)}" on:click={() => removeWidget(widget.id)}>✕</button>
            </div>

            {#if expandedControls === widget.id}
              <div class="control-panel">
                <span class="panel-label">Width</span>
                <button class="tab" aria-label="Narrower" disabled={widget.span <= 1} on:click={() => resize(widget.id, clampSize(widget.span - 1))}>−</button>
                <button class="tab" aria-label="Wider" disabled={widget.span >= 3 || widget.span >= gridColumns} on:click={() => resize(widget.id, clampSize(widget.span + 1))}>+</button>
                <span class="panel-label">Height</span>
                <button class="tab" aria-label="Shorter" disabled={widget.rows <= 1} on:click={() => resizeHeight(widget.id, clampSize(widget.rows - 1))}>−</button>
                <button class="tab" aria-label="Taller" disabled={widget.rows >= 3} on:click={() => resizeHeight(widget.id, clampSize(widget.rows + 1))}>+</button>
                <span class="panel-label">Text</span>
                <button class="tab" aria-label="Smaller text" on:click={() => setFontScale(widget.id, -0.1)}>A−</button>
                <button class="tab" aria-label="Larger text" on:click={() => setFontScale(widget.id, 0.1)}>A+</button>
                <button class="tab" on:click={() => resetFontScale(widget.id)}>Reset</button>
                <span class="panel-label">Move</span>
                <button class="tab" aria-label="Move left" on:click={() => move(index, index - 1)}>←</button>
                <button class="tab" aria-label="Move right" on:click={() => move(index, index + 1)}>→</button>
                <button class="tab" aria-label="Move up" on:click={() => move(index, index - gridColumns)}>↑</button>
                <button class="tab" aria-label="Move down" on:click={() => move(index, index + gridColumns)}>↓</button>
                <span class="panel-label">Auto</span>
                <button class="tab" on:click={() => autoSize(widget)}>Fit</button>
                <button class="tab" on:click={() => duplicateWidget(widget)}>Duplicate</button>
              </div>
            {/if}

            <ViewWidget type={widget.type} span={effectiveSpan(widget)} fontScale={fontScaleOf(widget)} fit />

            {#if sizing?.id === widget.id}
              <div class="size-badge" aria-hidden="true">{sizing.span} × {sizing.rows}</div>
            {/if}

            <button class="resize-handle-x" aria-label="Drag to resize {paletteLabel(widget.type)} width"
              title="Drag sideways or use ←/→" data-resize-axis="x"
              on:pointerdown={(event) => beginResize(event, widget, 'x')}
              on:keydown={(event) => onSizeKey(event, widget, 'x')}></button>
            <button class="resize-handle-y" aria-label="Drag to resize {paletteLabel(widget.type)} height"
              title="Drag vertically or use ↑/↓" data-resize-axis="y"
              on:pointerdown={(event) => beginResize(event, widget, 'y')}
              on:keydown={(event) => onSizeKey(event, widget, 'y')}></button>
            <button class="resize-handle-corner" aria-label="Drag to resize {paletteLabel(widget.type)} in both directions"
              title="Drag diagonally" data-resize-axis="xy"
              on:pointerdown={(event) => beginResize(event, widget, 'xy')}
              on:keydown={(event) => onSizeKey(event, widget, 'xy')}></button>
          </div>
        {:else}
          <div class="placeholder">Drag a widget here to start building your view.</div>
        {/each}
        {#if drag?.moved && drag.kind === 'palette' && drag.dropIndex >= widgets.length}
          <div class="drop-marker" role="listitem" aria-hidden="true"><span>＋</span><small>{drag.type ? paletteLabel(drag.type) : 'Widget'}</small></div>
        {/if}
      </div>
      <p class="muted small" style="margin-top:10px;">Tip: pull an edge or corner to resize (content scales to fit), ⠿ to reorder live, and ⚙ for fine sizing, text scale, row moves and duplication.</p>
    </div>

    <div class="card">
      <div class="eyebrow">Saved views</div><h2>Library</h2>
      <div style="display:grid; gap:8px; margin-top:12px;">
        {#each views as view (view.name)}
          <div class="saved">
            <strong>{view.name}</strong>
            <span class="muted small">{view.widgets.length} widgets · {view.updatedAt}</span>
            <div style="display:flex; gap:5px; flex-wrap:wrap; margin-top:6px;">
              <button class="tab" on:click={() => load(view)}>Load</button>
              <button class="tab" on:click={() => open(view.name)}>Open</button>
              <button class="tab" on:click={() => openNewTab(view.name)}>↗</button>
              <button class="tab" on:click={() => clone(view)}>Clone</button>
              <button class="tab" on:click={() => remove(view.name)}>Delete</button>
            </div>
          </div>
        {:else}<span class="muted small">No saved views yet.</span>{/each}
      </div>
    </div>
  </div>
</div>

{#if ghost}
  <div class="drag-ghost" style="left:{ghost.x + 16}px; top:{ghost.y + 16}px;" aria-hidden="true">
    <strong>{ghost.label}</strong><span>{ghost.detail}</span>
  </div>
{/if}

<style>
  .palette { display:flex; align-items:center; gap:8px; padding:10px 12px; border-radius:10px; border:1px solid var(--brand-border); background:var(--brand-surface-3); color:var(--brand-ink); cursor:grab; font-size:.86rem; text-align:left; touch-action:none; }
  .palette:hover, .palette:focus-visible { border-color:var(--brand-primary); }
  .builder-toolbar { display:flex; gap:6px; flex-wrap:wrap; align-items:center; margin-bottom:10px; }
  .builder-toolbar .tab { padding:5px 9px; font-size:.76rem; border-radius:8px; }
  .scale-control { display:inline-flex; align-items:center; gap:4px; margin-left:auto; padding-left:8px; border-left:1px solid var(--brand-border); }
  .canvas { display:grid; grid-template-columns:repeat(auto-fit, minmax(240px,1fr)); grid-auto-rows:minmax(130px,auto); gap:14px; min-height:280px; padding:12px; border:1px dashed var(--brand-border); border-radius:14px; transition:box-shadow .2s ease, background .2s ease; }
  .canvas.dense { grid-auto-flow: row dense; }
  .canvas.dragging { background:color-mix(in srgb, var(--brand-primary) 6%, transparent); }
  .canvas.dragging, .canvas.resizing { user-select:none; }
  .canvas-item { position:relative; min-width:0; animation:itemIn .18s ease-out; }
  .canvas-item.wide, .canvas-item :global(.widget.wide) { grid-column:span 2; }
  .canvas-item.extra, .canvas-item :global(.widget.extra) { grid-column:span 3; }
  .canvas-item.tall { grid-row:span 2; }
  .canvas-item.xtall { grid-row:span 3; }
  .canvas-item.dragging { opacity:.45; }
  .canvas-item.resizing { box-shadow:0 0 0 2px var(--brand-primary); }
  .widget-controls { display:flex; gap:4px; align-items:center; flex-wrap:wrap; margin-bottom:6px; }
  .widget-controls .tab, .control-panel .tab { padding:4px 7px; font-size:.72rem; min-width:24px; min-height:24px; }
  .widget-controls .tab.danger { color:var(--loss); }
  .size-pill { padding:3px 6px; font-size:.68rem; min-width:34px; text-align:center; }
  .control-panel { display:flex; flex-wrap:wrap; gap:4px; align-items:center; padding:6px; margin-bottom:6px; background:var(--brand-surface-3); border:1px solid var(--brand-border); border-radius:8px; }
  .panel-label { font-size:.64rem; text-transform:uppercase; letter-spacing:.08em; color:var(--brand-muted); margin-left:4px; }
  .canvas-item :global(.widget) { height:100%; min-height:100%; }
  .drag-handle { padding:3px 7px; border:1px solid var(--brand-border); border-radius:7px; background:var(--brand-surface-3); color:var(--brand-accent); cursor:grab; touch-action:none; }
  .drag-handle:active { cursor:grabbing; }
  .resize-handle-x, .resize-handle-y, .resize-handle-corner {
    position:absolute; z-index:3; border:0; padding:0; background:transparent; opacity:.45;
    touch-action:none; transition:background .16s ease, transform .16s ease, opacity .16s ease;
  }
  .canvas-item:hover .resize-handle-x, .canvas-item:hover .resize-handle-y, .canvas-item:hover .resize-handle-corner,
  .canvas-item:focus-within .resize-handle-x, .canvas-item:focus-within .resize-handle-y, .canvas-item:focus-within .resize-handle-corner { opacity:1; }
  .resize-handle-x { top:52px; bottom:10px; right:-7px; width:18px; cursor:ew-resize; border-radius:9px; }
  .resize-handle-y { left:10px; right:10px; bottom:-7px; height:18px; cursor:ns-resize; border-radius:9px; }
  .resize-handle-corner { right:-8px; bottom:-8px; width:24px; height:24px; cursor:nwse-resize; border-radius:50%; background:var(--brand-primary); opacity:1; box-shadow:0 2px 10px rgba(0,0,0,.35); }
  .resize-handle-x::after, .resize-handle-y::after { content:'⋮'; position:absolute; inset:0; display:grid; place-items:center; color:var(--brand-muted); font-size:.75rem; opacity:0; transition:opacity .16s ease; }
  .resize-handle-y::after { content:'⋯'; }
  .resize-handle-x:hover, .resize-handle-y:hover, .resize-handle-x:focus-visible, .resize-handle-y:focus-visible { background:rgba(56,189,248,.18); }
  .resize-handle-x:hover::after, .resize-handle-y:hover::after, .resize-handle-x:focus-visible::after, .resize-handle-y:focus-visible::after { opacity:1; }
  .resize-handle-corner:hover { transform:scale(1.18); }
  .size-badge { position:absolute; top:6px; right:10px; z-index:4; padding:3px 8px; border-radius:999px; background:var(--brand-primary); color:var(--brand-on-primary); font-weight:800; font-size:.72rem; pointer-events:none; }
  .drop-marker { display:grid; place-items:center; gap:2px; min-height:110px; border:2px dashed var(--brand-primary); border-radius:12px; color:var(--brand-primary); background:color-mix(in srgb, var(--brand-primary) 10%, transparent); font-weight:800; animation:markerPulse .9s ease-in-out infinite alternate; }
  .drop-marker small { font-weight:600; font-size:.7rem; color:var(--brand-ink); opacity:.8; }
  .drag-ghost { position:fixed; z-index:860; pointer-events:none; display:grid; gap:2px; padding:9px 13px; border-radius:11px; background:var(--brand-primary); color:var(--brand-on-primary); box-shadow:0 14px 36px rgba(0,0,0,.45); font-size:.78rem; animation:ghostIn .18s ease-out both; }
  .drag-ghost span { opacity:.85; font-size:.7rem; }
  .saved { padding:10px; border-radius:10px; background:var(--brand-surface-3); border:1px solid var(--brand-border); display:grid; gap:3px; }
  @keyframes ghostIn { from { transform:scale(.86); opacity:0; } to { transform:none; opacity:1; } }
  @keyframes itemIn { from { transform:scale(.97); opacity:0; } to { transform:none; opacity:1; } }
  @keyframes markerPulse { from { opacity:.6; } to { opacity:1; } }
  @media (prefers-reduced-motion: reduce) {
    .canvas-item, .drop-marker, .drag-ghost { animation:none; }
  }
  @media (max-width: 1100px) { .grid { grid-template-columns:1fr !important; } }
</style>
