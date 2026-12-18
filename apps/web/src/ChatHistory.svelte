<script>
  import Icon from './Icon.svelte'
  import { groupChats } from './lib/chat.js'
  import { reveal } from './lib/motion.js'

  // find is bindable so the side column and the phone drawer share one search
  let { sessions, current, busy, onchoose, find = $bindable('') } = $props()
  const groups = $derived(groupChats(sessions, find))
</script>

<button class="new" disabled={busy} onclick={() => onchoose(0)}><Icon name="compose" /> Chat baru</button>
{#if sessions.length > 5}
  <label class="find">
    <Icon name="search" size={16} />
    <input type="search" bind:value={find} placeholder="Cari chat" aria-label="Cari chat" />
  </label>
{/if}
<nav aria-label="Riwayat chat">
  {#each groups as g (g.label)}
    <h2>{g.label}</h2>
    {#each g.items as c (c.id)}
      <button transition:reveal class="item" class:on={c.id === current} aria-current={c.id === current ? 'page' : undefined} disabled={busy} onclick={() => onchoose(c.id)}>{c.title}</button>
    {/each}
  {:else}
    <p class="muted none">{find ? 'Tidak ada chat yang cocok.' : 'Belum ada chat.'}</p>
  {/each}
</nav>

<style>
  .muted {
    color: var(--muted);
    font-size: 13px;
  }
  @media (min-width: 900px) {
    /* the column sits on the page background, so fills step up to surface */
    :global(.side) .find,
    :global(.side) .item.on {
      background: var(--surface);
    }
  }
  .new,
  .item {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 40px;
    padding: 8px 10px;
    border: 0;
    border-radius: 10px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 14px;
    text-align: left;
  }
  .new {
    font-weight: 600;
    margin-bottom: 4px;
  }
  .item {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--muted);
  }
  .item.on {
    background: var(--bg);
    color: var(--text);
    font-weight: 600;
  }
  @media (hover: hover) and (min-width: 900px) {
    :global(.side) .new:hover:not(:disabled),
    :global(.side) .item:hover:not(:disabled, .on) {
      background: var(--surface);
    }
  }
  @media (hover: hover) {
    .new:hover:not(:disabled),
    .item:hover:not(:disabled, .on) {
      background: var(--bg);
      color: var(--text);
    }
  }
  .find {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 6px;
    padding: 0 10px;
    border-radius: 10px;
    background: var(--bg);
    color: var(--muted);
  }
  .find input {
    flex: 1;
    min-width: 0;
    padding: 9px 0;
    border: 0;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 14px;
    outline: none;
  }
  .find:focus-within {
    box-shadow: 0 0 0 2px var(--accent);
  }
  nav h2 {
    margin: 14px 10px 4px;
    color: var(--muted);
    font-size: 12px;
    font-weight: 600;
  }
  .none {
    padding: 8px 10px;
  }
</style>
