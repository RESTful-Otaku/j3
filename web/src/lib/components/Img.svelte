<script lang="ts">
  // Hardened <img>: safe src, error fallback, no CLS, lazy, a11y.
  export let src: string | null | undefined = '';
  export let alt: string = '';
  export let fallback: string = ''; // URL or inline placeholder shown on error/empty
  export let cls: string = '';
  export let width: string | number | undefined = undefined;
  export let height: string | number | undefined = undefined;
  export let eager: boolean = false;

  let failed = false;
  $: safeSrc = !failed && src && String(src).trim() !== '' ? String(src) : (fallback || null);
</script>

{#if safeSrc}
  <img
    class={cls}
    src={safeSrc}
    {alt}
    {width}
    {height}
    loading={eager ? 'eager' : 'lazy'}
    decoding="async"
    on:error={() => { failed = true; }}
  />
{:else if !src || !String(src).trim()}
  <span class="img-placeholder {cls}" aria-hidden="true" role="img" aria-label={alt}></span>
{/if}

<style>
  .img-placeholder { display: inline-block; background: var(--brand-surface-3, #1e293b); min-width: 1px; min-height: 1px; }
</style>
