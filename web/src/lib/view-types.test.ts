import { afterEach, describe, expect, it } from 'vitest';
import {
  WIDGET_DEFAULT_SIZES, WIDGET_PALETTE, clampFontScale, clampSize, insertionIndex, loadViews,
  saveViews, sizeFromDelta,
} from './view-types';

function stubStorage() {
  const data = new Map<string, string>();
  const storage: Storage = {
    get length() { return data.size; },
    clear: () => data.clear(),
    getItem: (key) => data.get(key) ?? null,
    key: (index) => [...data.keys()][index] ?? null,
    removeItem: (key) => { data.delete(key); },
    setItem: (key, value) => { data.set(key, String(value)); },
  };
  Object.defineProperty(globalThis, 'localStorage', { value: storage, configurable: true });
  return storage;
}

describe('view sizing helpers', () => {
  it('clamps to the three supported grid sizes', () => {
    expect(clampSize(-5)).toBe(1);
    expect(clampSize(1.6)).toBe(2);
    expect(clampSize(99)).toBe(3);
  });

  it('snaps pointer deltas to grid tracks including the gap', () => {
    expect(sizeFromDelta(1, 120, 240, 14)).toBe(1);
    expect(sizeFromDelta(1, 260, 240, 14)).toBe(2);
    expect(sizeFromDelta(2, 508, 240, 14)).toBe(3);
    expect(sizeFromDelta(3, -508, 240, 14)).toBe(1);
  });

  it('finds the nearest insertion point in a grid', () => {
    const rects = [
      { x: 0, y: 0, width: 100, height: 100 },
      { x: 120, y: 0, width: 100, height: 100 },
      { x: 0, y: 120, width: 100, height: 100 },
    ];
    expect(insertionIndex({ x: 20, y: 20 }, rects)).toBe(0);
    expect(insertionIndex({ x: 210, y: 50 }, rects)).toBe(2);
    expect(insertionIndex({ x: 50, y: 190 }, rects)).toBe(3);
    expect(insertionIndex({ x: 10, y: 10 }, [])).toBe(0);
  });
});

describe('saved views', () => {
  afterEach(() => { stubStorage().clear(); });

  it('round-trips saved views', () => {
    stubStorage();
    const views = [{
      name: 'Mat wall',
      updatedAt: 'today',
      widgets: [{ id: 'a', type: 'clock' as const, span: 2 as const, rows: 3 as const }],
    }];
    saveViews(views);
    expect(loadViews()).toEqual(views);
  });

  it('recovers from corrupt storage and malformed widgets', () => {
    const storage = stubStorage();
    storage.setItem('j3-custom-views', 'not json');
    expect(loadViews()).toEqual([]);

    storage.setItem('j3-custom-views', JSON.stringify([
      null,
      { name: 'Broken', widgets: 'no' },
      { name: 'Mixed', updatedAt: 'now', widgets: [
        null,
        { id: 'skip', type: 'nope', span: 9, rows: -2 },
        { id: 'keep', type: 'medals', span: 9, rows: 0 },
      ] },
    ]));
    expect(loadViews()).toEqual([{
      name: 'Mixed', updatedAt: 'now',
      widgets: [{ id: 'keep', type: 'medals', span: 3, rows: 1 }],
    }]);
  });
});

describe('text scale and auto sizing', () => {
  it('clamps text scale to the supported range in 5% steps', () => {
    expect(clampFontScale(Number.NaN)).toBe(1);
    expect(clampFontScale(0.1)).toBe(0.8);
    expect(clampFontScale(9)).toBe(1.6);
    expect(clampFontScale(1.234)).toBe(1.25);
  });

  it('has a sensible default size for every palette widget', () => {
    for (const item of WIDGET_PALETTE) {
      const preset = WIDGET_DEFAULT_SIZES[item.type];
      expect(preset, item.type).toBeTruthy();
      expect(preset.span).toBeGreaterThanOrEqual(1);
      expect(preset.span).toBeLessThanOrEqual(3);
      expect(preset.rows).toBeGreaterThanOrEqual(1);
      expect(preset.rows).toBeLessThanOrEqual(3);
    }
  });

  it('normalises a saved per-widget text scale on load', () => {
    stubStorage().setItem('j3-custom-views', JSON.stringify([{
      name: 'Scaled', updatedAt: 'today',
      widgets: [
        { id: 'a', type: 'clock', span: 1, rows: 1, fontScale: 1.37 },
        { id: 'b', type: 'scoreboard', span: 2, rows: 1, fontScale: 9 },
      ],
    }]));
    const [view] = loadViews();
    expect(view.widgets[0].fontScale).toBe(1.35);
    expect(view.widgets[1].fontScale).toBe(1.6);
  });
});
