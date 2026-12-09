<script>
  import Icon from './Icon.svelte'
  import { raw, short } from './lib/chat.js'

  // a pill in the composer opening a popover (light dismiss + Esc come with popover)
  let { models, model = $bindable(), disabled } = $props()
  let menu, pill
  function pick(m) {
    model = m
    menu.hidePopover()
    try { localStorage.chatModel = model } catch {}
  }
  function place(e) {
    if (e.newState !== 'open') return
    // right edge on the pill's, kept 8px inside the screen on both sides
    const r = pill.getBoundingClientRect()
    menu.style.left = `${Math.max(8, Math.min(r.right, innerWidth - 8) - menu.offsetWidth)}px`
    menu.style.bottom = `${innerHeight - r.top + 8}px`
  }
</script>

<button type="button" class="pill" bind:this={pill} popovertarget="models" {disabled} aria-label="Model: {short(model)}">
  <Icon name="layers" size={16} />{short(model)}
</button>
<div class="menu" id="models" popover bind:this={menu} ontoggle={place} role="menu" aria-label="Pilih model">
  {#each models as m (m)}
    <button type="button" role="menuitemradio" aria-checked={m === model} class:on={m === model} onclick={() => pick(m)}>
      <Icon name="layers" size={16} />
      <b>{short(m)}</b>
      <span>{raw(m)}</span>
      {#if m === model}<Icon name="check" size={18} />{/if}
    </button>
  {/each}
</div>

<style>
  .pill {
    grid-column: 2;
    justify-self: end;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 40px;
    padding: 0 14px 0 12px;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 14px;
  }
  .pill :global(svg) {
    color: var(--muted);
  }
  /* popover in the top layer, placed above the pill by place() */
  .menu {
    position: fixed;
    inset: auto;
    margin: 0;
    width: min(340px, calc(100vw - 16px));
    padding: 6px;
    border: 1px solid var(--line);
    border-radius: 18px;
    background: var(--surface);
    color: var(--text);
    box-shadow: 0 16px 40px rgb(0 0 0 / 0.28);
  }
  .menu:popover-open {
    transition:
      opacity 160ms var(--ease-out),
      translate 160ms var(--ease-out);
  }
  @starting-style {
    .menu:popover-open {
      opacity: 0;
      translate: 0 6px;
    }
  }
  .menu button {
    display: flex;
    align-items: baseline;
    gap: 10px;
    width: 100%;
    min-height: 44px;
    padding: 10px 12px;
    border: 0;
    border-radius: 12px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 15px;
    text-align: left;
  }
  .menu button > :global(svg) {
    align-self: center;
    color: var(--muted);
  }
  .menu button > :global(svg:last-child) {
    color: var(--accent);
  }
  .menu b {
    font-weight: 600;
  }
  .menu span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--muted);
    font-size: 13px;
  }
  .menu .on {
    background: var(--bg);
  }
  @media (hover: hover) {
    .menu button:hover:not(.on) {
      background: var(--bg);
    }
  }
</style>
