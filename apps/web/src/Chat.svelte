<script>
  import { tick } from 'svelte'
  import { api } from './lib/api.js'
  import { act, fmtTime } from './lib/store.svelte.js'
  import PageHead from './PageHead.svelte'
  import Icon from './Icon.svelte'

  let messages = $state([])
  let sessions = $state([])
  let current = $state(0) // 0 = new chat, created on the first message
  let models = $state([])
  let model = $state('')
  try { model = localStorage.chatModel || '' } catch {}
  let text = $state('')
  let busy = $state(false)
  // seconds Hermes has been working: a slow answer reads as progress, not a hang
  let elapsed = $state(0)
  $effect(() => {
    if (!busy) return
    elapsed = 0
    const t = setInterval(() => elapsed++, 1000)
    return () => clearInterval(t)
  })
  let error = $state('')
  let end

  const scroll = () => tick().then(() => end?.scrollIntoView({ block: 'end' }))
  api('/chat')
    .then((r) => {
      sessions = r.sessions ?? []
      models = r.models ?? []
      if (!models.includes(model)) model = models[0] ?? ''
      let last = 0
      try { last = +localStorage.chatSession || 0 } catch {}
      open(sessions.some((c) => c.id === last) ? last : (sessions[0]?.id ?? 0))
    })
    .catch((e) => (error = e.message))

  // history: a side column on desktop, a drawer from the left on phones
  let drawer
  let find = $state('')
  const DAY = 864e5
  const shown = $derived(sessions.filter((c) => c.title.toLowerCase().includes(find.trim().toLowerCase())))
  const groups = $derived.by(() => {
    const today = new Date().setHours(0, 0, 0, 0)
    const label = (at) => {
      const d = (today - new Date(at)) / DAY
      return d <= 0 ? 'Hari ini' : d <= 1 ? 'Kemarin' : d <= 7 ? '7 hari terakhir' : d <= 30 ? '30 hari terakhir' : 'Lebih lama'
    }
    const out = []
    for (const c of shown) {
      const l = label(c.updated_at)
      if (out.at(-1)?.label !== l) out.push({ label: l, items: [] })
      out.at(-1).items.push(c)
    }
    return out
  })
  function choose(id) {
    drawer?.close()
    if (id !== current || !id) open(id)
  }

  async function open(id) {
    current = id
    error = ''
    try { localStorage.chatSession = id } catch {}
    messages = id ? ((await api(`/chat/${id}`).catch((e) => ((error = e.message), {}))).messages ?? []) : []
    scroll()
  }

  async function send(e) {
    e.preventDefault()
    const q = text.trim()
    if (!q || busy) return
    busy = true
    error = ''
    messages.push({ id: 'pending', role: 'user', text: q })
    text = ''
    scroll()
    try {
      const r = await api('/chat', { method: 'POST', body: { text: q, model, session_id: current } })
      messages.splice(-1, 1, ...r.messages)
      sessions = [r.session, ...sessions.filter((c) => c.id !== r.session.id)]
      if (!current) {
        current = r.session.id
        try { localStorage.chatSession = current } catch {}
      }
    } catch (err) {
      messages.pop()
      text = q
      error = err.message
    }
    busy = false
    scroll()
  }

  async function remove() {
    if (!(await act(`/chat/${current}`, 'DELETE'))) {
      // e.g. 404 when another device already deleted it: drop it only if the server no longer has it
      const r = await api('/chat').catch(() => null)
      if (!r?.sessions || r.sessions.some((c) => c.id === current)) return
    }
    sessions = sessions.filter((c) => c.id !== current)
    open(0)
  }
  // model switcher: a pill in the composer opening a popover (light dismiss + Esc come with popover)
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
  const raw = (m) => m.slice(m.indexOf(':') + 1).replace(/^.*\//, '')
  // "9router:cc/claude-haiku-4-5-20251001" -> "Haiku 4.5"; anything else keeps its own name
  const short = (m) => {
    const name = m.slice(m.indexOf(':') + 1).replace(/^.*\//, '').replace(/^claude-/, '').replace(/-\d{8}$/, '')
    const [word, ...ver] = name.split('-')
    return ver.length && ver.every((v) => /^\d+$/.test(v)) ? word[0].toUpperCase() + word.slice(1) + ' ' + ver.join('.') : name
  }

  // replies use light markdown: keep the text, turn **bold** into <b>
  const esc = (s) => s.replace(/[&<>]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;' })[c])
  const rich = (s) => esc(s).replace(/\*\*(.+?)\*\*/g, '<b>$1</b>')
  const keydown = (e) => e.key === 'Enter' && !e.shiftKey && !e.isComposing && send(e)
</script>

{#snippet history()}
  <button class="new" disabled={busy} onclick={() => choose(0)}><Icon name="compose" /> Chat baru</button>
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
        <button class="item" class:on={c.id === current} aria-current={c.id === current ? 'page' : undefined} disabled={busy} onclick={() => choose(c.id)}>{c.title}</button>
      {/each}
    {:else}
      <p class="muted none">{find ? 'Tidak ada chat yang cocok.' : 'Belum ada chat.'}</p>
    {/each}
  </nav>
{/snippet}

<div class="chat">
<aside class="side">{@render history()}</aside>
<dialog class="drawer" bind:this={drawer} onclick={(e) => e.target === drawer && drawer.close()}>
  <div class="drawer-head">
    <strong>Riwayat chat</strong>
    <button class="icon" aria-label="Tutup" onclick={() => drawer.close()}><Icon name="left" /></button>
  </div>
  {@render history()}
</dialog>

<div class="talk">
<PageHead title={sessions.find((c) => c.id === current)?.title ?? 'Asisten'}>
  <button class="icon only-phone" aria-label="Riwayat chat" onclick={() => drawer.showModal()}><Icon name="panel" /></button>
  <button class="icon" aria-label="Chat baru" disabled={busy} onclick={() => choose(0)}><Icon name="compose" /></button>
</PageHead>

<p class="muted intro">Dijawab oleh Hermes{#if model}{' '}pakai <b>{short(model)}</b>{/if}.</p>

<section class="log" aria-live="polite">
  {#each messages as m (m.id)}
    <div class="msg {m.role}">
      <p>{@html rich(m.text)}</p>
      {#if m.created_at}<time>{fmtTime.format(new Date(m.created_at))}{#if m.model}{' · '}{short(m.model)}{/if}</time>{/if}
    </div>
  {:else}
    <div class="hello card">
      <span class="avatar" style:--hue="var(--h-teal)"><Icon name="chat" /></span>
      <p>Tanya apa saja soal keuanganmu. Contoh:</p>
      {#each ['Bulan ini paling boros di mana?', 'Sisa budget makan masih aman?', 'Berapa total asetku sekarang?'] as q}
        <button onclick={() => (text = q)}>{q}</button>
      {/each}
    </div>
  {/each}
  {#if busy}
    <div class="msg assistant typing">
      <p>
        <span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>
        <span class="shimmer" role="status">Hermes{#if model}{' '}({short(model)}){/if} sedang melihat datamu…</span>
        <span class="secs" aria-hidden="true" class:shown={elapsed >= 3}>{elapsed} detik</span>
      </p>
    </div>
  {/if}
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  <div bind:this={end}></div>
</section>

<form class="ask" onsubmit={send}>
  <textarea bind:value={text} onkeydown={keydown} rows="1" placeholder="Tulis pertanyaan…" aria-label="Pertanyaan" maxlength="4000"></textarea>
  {#if models.length > 1}
    <button type="button" class="pill" bind:this={pill} popovertarget="models" disabled={busy} aria-label="Model: {short(model)}">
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
  {/if}
  <button class="primary" disabled={busy || !text.trim()} aria-label="Kirim"><Icon name="send" /></button>
</form>
{#if current}<button class="clear" disabled={busy} onclick={remove}>Hapus chat ini</button>{/if}
</div>
</div>

<style>
  .muted {
    color: var(--muted);
    font-size: 13px;
  }
  .intro {
    margin: -4px 0 12px;
  }
  /* ---- history: drawer on phones, a column beside the chat on desktop ---- */
  .side {
    display: none;
  }
  .talk {
    min-width: 0;
  }
  .talk :global(h1) {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  @media (min-width: 900px) {
    .chat {
      display: grid;
      grid-template-columns: 240px minmax(0, 1fr);
      gap: 28px;
      align-items: start;
    }
    .side {
      position: sticky;
      top: 28px;
      display: flex;
      flex-direction: column;
      gap: 2px;
      max-height: calc(100dvh - 56px);
      overflow-y: auto;
    }
    .talk :global(.act .only-phone) {
      display: none;
    }
    /* the column sits on the page background, so fills step up to surface */
    .side .find,
    .side .item.on {
      background: var(--surface);
    }
  }
  .drawer {
    border: 0;
    padding: 12px 10px calc(12px + env(safe-area-inset-bottom));
    margin: 0 auto 0 0;
    width: min(320px, 86vw);
    height: 100dvh;
    max-height: none;
    flex-direction: column;
    gap: 2px;
    background: var(--surface);
    color: var(--text);
    overflow-y: auto;
  }
  .drawer[open] {
    display: flex;
    transition: translate var(--t-sheet) var(--ease-out);
  }
  .drawer::backdrop {
    background: rgb(0 0 0 / 0.45);
  }
  @starting-style {
    .drawer[open] {
      translate: -100% 0;
    }
  }
  .drawer-head .icon {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border: 0;
    border-radius: 50%;
    background: var(--bg);
    color: var(--text);
  }
  .drawer-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 4px 8px 10px;
    font-size: 15px;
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
    .side .new:hover:not(:disabled),
    .side .item:hover:not(:disabled, .on) {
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
  .clear {
    border: 0;
    background: none;
    color: var(--muted);
    font-size: 13px;
    padding: 4px 0;
  }
  .clear {
    display: block;
    margin: 8px auto 0;
  }
  .log {
    display: grid;
    gap: 10px;
    padding-bottom: 12px;
  }
  .msg {
    max-width: 85%;
    display: grid;
    gap: 2px;
  }
  .msg p {
    margin: 0;
    padding: 10px 14px;
    border-radius: 16px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-size: 15px;
    line-height: 1.45;
  }
  .user {
    justify-self: end;
    justify-items: end;
  }
  .user p {
    background: var(--accent);
    color: var(--on-accent);
    border-bottom-right-radius: 4px;
  }
  .assistant p {
    background: var(--surface);
    box-shadow: var(--shadow);
    border-bottom-left-radius: 4px;
  }
  .typing p {
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: center;
    column-gap: 10px;
    color: var(--muted);
  }
  .dots {
    display: inline-flex;
    gap: 4px;
  }
  .dots i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--accent);
    animation: hop 1.2s cubic-bezier(0.16, 1, 0.3, 1) infinite;
  }
  .dots i:nth-child(2) {
    animation-delay: 0.15s;
  }
  .dots i:nth-child(3) {
    animation-delay: 0.3s;
  }
  @keyframes hop {
    0%, 60%, 100% {
      transform: translateY(0);
      opacity: 0.35;
    }
    30% {
      transform: translateY(-4px);
      opacity: 1;
    }
  }
  /* a highlight sweeping across the muted text: still working */
  .shimmer {
    background: linear-gradient(90deg, var(--muted) 40%, var(--text) 50%, var(--muted) 60%) 100% 0 / 250% 100%;
    -webkit-background-clip: text;
    background-clip: text;
    color: transparent;
    animation: sweep 2.4s linear infinite;
  }
  @keyframes sweep {
    to {
      background-position: 0 0;
    }
  }
  /* its line is reserved from the start, so the bubble never jumps when it appears */
  .secs {
    grid-column: 2;
    font-size: 12px;
    font-variant-numeric: tabular-nums;
    opacity: 0;
    transition: opacity 0.3s cubic-bezier(0.16, 1, 0.3, 1);
  }
  .secs.shown {
    opacity: 1;
  }
  @media (prefers-reduced-motion: reduce) {
    .dots i {
      animation: none;
      opacity: 0.6;
    }
    .shimmer {
      animation: none;
      background: none;
      color: var(--muted);
    }
  }
  time {
    color: var(--muted);
    font-size: 11px;
    padding: 0 6px;
  }
  .hello {
    display: grid;
    justify-items: start;
    gap: 8px;
  }
  .hello p {
    margin: 0;
    color: var(--muted);
    font-size: 14px;
  }
  .hello button {
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface);
    color: var(--text);
    padding: 8px 14px;
    font-size: 14px;
    text-align: left;
  }
  .err {
    margin: 0;
    color: var(--out);
    font-size: 14px;
  }
  .ask {
    position: sticky;
    bottom: calc(env(safe-area-inset-bottom) + 84px);
    display: grid;
    grid-template-columns: 1fr auto auto;
    align-items: center;
    gap: 8px;
    padding: 8px;
    border-radius: 20px;
    background: var(--surface);
    box-shadow: var(--shadow);
  }
  @media (min-width: 900px) {
    .ask {
      bottom: 16px;
    }
  }
  .ask textarea {
    grid-column: 1 / -1;
  }
  .ask .pill {
    grid-column: 2;
    justify-self: end;
    display: flex;
    gap: 6px;
    width: auto;
    padding: 0 14px 0 12px;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 14px;
  }
  .ask .pill :global(svg) {
    color: var(--muted);
  }
  .ask .primary {
    grid-column: 3;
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
  .ask .menu button {
    display: flex;
    align-items: baseline;
    gap: 10px;
    width: 100%;
    min-height: 44px;
    padding: 10px 12px;
    border: 0;
    border-radius: 12px;
    height: auto;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 15px;
    text-align: left;
  }
  .ask .menu button > :global(svg) {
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
  textarea {
    min-height: 40px;
    max-height: 140px;
    field-sizing: content;
    resize: none;
    border: 0;
    background: none;
    padding: 9px 8px;
    font: inherit;
    font-size: 15px;
    color: var(--text);
  }
  textarea:focus {
    outline: none;
  }
  .ask:focus-within {
    outline: 2px solid var(--accent);
  }
  .ask button {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    padding: 0;
    border-radius: 50%;
  }
</style>
