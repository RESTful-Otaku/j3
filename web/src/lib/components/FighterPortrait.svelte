<script lang="ts">
  import { accessibility } from '../accessibility';
  import { apiUrl } from '../api';
  import { readableInk } from '../event-brand';

  export let src: string;
  export let label: string;
  export let size: string = '44px';
  export let fallback: string = '';
  export let clubColour: string = '#64748b';

  let failed = false;
  // Respect the accessibility preference: photos can be turned off entirely.
  $: showPhotos = $accessibility.showFighterPhotos;
  $: hasPhoto = showPhotos && !failed && !!src && src.trim() !== '';
  // HTML width/height are unitless integers; a CSS length like "44px" must not
  // be passed through as-is. The wrapper already reserves the exact box, so
  // ratio attributes are only a nicety when the size is a plain pixel value.
  $: pixelSize = /^\d+px$/.test(size) ? Number(size.slice(0, -2)) : null;
  $: initials = (fallback || (label || '?').trim().split(/\s+/).map((part) => part[0]).join('')).slice(0, 3).toUpperCase();
  $: ink = readableInk(clubColour);
</script>

<div class="portrait-wrapper" style="--portrait-size: {size}; --portrait-colour: {clubColour}; --portrait-ink: {ink};">
  {#if hasPhoto}
    <img
      class="portrait-photo"
      src={apiUrl(src)}
      loading="lazy"
      decoding="async"
      alt={label}
      width={pixelSize ?? undefined}
      height={pixelSize ?? undefined}
      on:error={() => { failed = true; }}
    />
  {:else}
    <span class="portrait-fallback" aria-hidden="true">{initials}</span>
  {/if}
</div>

<style>
  .portrait-wrapper {
    display: grid;
    place-items: center;
    width: var(--portrait-size);
    height: var(--portrait-size);
    border-radius: 50%;
    overflow: hidden;
    /* Scale the ring with the portrait: 2px would eat a 24px avatar. */
    border: max(1px, calc(var(--portrait-size) * 0.045)) solid rgba(255, 255, 255, 0.3);
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
    flex: none;
    background: var(--portrait-colour);
  }
  .portrait-photo {
    width: 100%;
    height: 100%;
    /* Portrait photos from the media set are mostly taller than wide; bias
       the crop upward so faces are never cut off in a circle. */
    object-fit: cover;
    object-position: 50% 25%;
    display: block;
  }
  .portrait-fallback {
    width: 100%;
    height: 100%;
    display: grid;
    place-items: center;
    background: var(--portrait-colour);
    color: var(--portrait-ink);
    font-weight: 800;
    font-size: clamp(0.5rem, calc(var(--portrait-size) * 0.3), 3rem);
    line-height: 1;
    letter-spacing: 0.02em;
  }
</style>
