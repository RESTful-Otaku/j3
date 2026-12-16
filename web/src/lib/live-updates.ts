import { get } from 'svelte/store';
import { api, type FightState } from './api';
import { appMode } from './demo-replay';

export type LiveFrame = {
  type: string;
  fightId?: string;
  payload?: Record<string, unknown>;
};

type Listener = { predicate: (frame: LiveFrame) => boolean; callback: () => void; timer?: number };
export type RawLiveFrame = { type: string; fightId?: string; payload?: FightState };

const listeners = new Set<Listener>();
const rawListeners = new Set<(frame: RawLiveFrame) => void>();
let closeStream: (() => void) | null = null;

function ensureStream() {
  if (closeStream || typeof window === 'undefined') return;
  closeStream = api.eventStream((event) => {
    // Replay mode owns the visible state; live frames must never mutate it.
    if (get(appMode) === 'sim') return;
    const frame = event as unknown as LiveFrame;
    for (const listener of listeners) {
      if (!listener.predicate(frame)) continue;
      if (listener.timer !== undefined) window.clearTimeout(listener.timer);
      listener.timer = window.setTimeout(() => {
        listener.timer = undefined;
        listener.callback();
      }, 120);
    }
    for (const listener of rawListeners) {
      try { listener(frame as unknown as RawLiveFrame); } catch { /* one view must not break the stream */ }
    }
  });
}

export function onLiveFrame(
  predicate: (frame: LiveFrame) => boolean,
  callback: () => void,
): () => void {
  const listener: Listener = { predicate, callback };
  listeners.add(listener);
  ensureStream();
  return () => {
    if (listener.timer !== undefined && typeof window !== 'undefined') window.clearTimeout(listener.timer);
    listeners.delete(listener);
    if (listeners.size === 0 && rawListeners.size === 0 && closeStream) {
      closeStream();
      closeStream = null;
    }
  };
}

/**
 * Subscribe to raw live frames (score payloads, clock ticks) from the single
 * shared EventSource. Prefer this over api.eventStream in components: multiple
 * EventSources exhaust the browser's per-origin connection pool.
 */
export function subscribeLive(handler: (frame: RawLiveFrame) => void): () => void {
  rawListeners.add(handler);
  ensureStream();
  return () => {
    rawListeners.delete(handler);
    if (listeners.size === 0 && rawListeners.size === 0 && closeStream) {
      closeStream();
      closeStream = null;
    }
  };
}

/** Refetch a dataset when one of the supplied server invalidation kinds changes. */
export function onLiveChange(kinds: string[], callback: () => void): () => void {
  return onLiveFrame(
    (frame) => frame.type === 'state.changed' &&
      (String(frame.payload?.kind ?? '') === '*' || kinds.includes(String(frame.payload?.kind ?? ''))),
    callback,
  );
}

/** Refetch when any known fight payload changes (scores, clock, outcomes). */
export function onFightChange(callback: () => void): () => void {
  return onLiveFrame((frame) => frame.type.startsWith('fight.') || frame.type === 'clock', callback);
}
