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
  function pick() {
    try { localStorage.chatModel = model } catch {}
  }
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

<PageHead title="Asisten">
  <button class="icon" aria-label="Chat baru" disabled={busy} onclick={() => open(0)}><Icon name="plus" /></button>
</PageHead>

{#if sessions.length}
  <select class="sessions" value={current} disabled={busy} onchange={(e) => open(+e.currentTarget.value)} aria-label="Pilih chat">
    <option value={0}>Chat baru</option>
    {#each sessions as c (c.id)}<option value={c.id}>{c.title}</option>{/each}
  </select>
{/if}
<p class="muted intro">Dijawab oleh Hermes{#if model}{' '}pakai <b>{short(model)}</b>{/if}. Tiap chat punya konteks sendiri.</p>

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
  {#if models.length > 1}
    <select bind:value={model} onchange={pick} disabled={busy} aria-label="Model">
      {#each models as m}<option value={m}>{short(m)}</option>{/each}
    </select>
  {/if}
  <textarea bind:value={text} onkeydown={keydown} rows="1" placeholder="Tulis pertanyaan…" aria-label="Pertanyaan" maxlength="4000"></textarea>
  <button class="primary" disabled={busy || !text.trim()} aria-label="Kirim"><Icon name="send" /></button>
</form>
{#if current}<button class="clear" disabled={busy} onclick={remove}>Hapus chat ini</button>{/if}

<style>
  .muted {
    color: var(--muted);
    font-size: 13px;
  }
  .intro {
    margin: -4px 0 12px;
  }
  .sessions {
    width: 100%;
    margin-bottom: 8px;
    padding: 10px 12px;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-size: 15px;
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
    grid-template-columns: 1fr auto;
    align-items: end;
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
  .ask select {
    grid-column: 1 / -1;
    justify-self: start;
    border: 0;
    border-radius: 999px;
    background: var(--bg);
    color: var(--muted);
    padding: 4px 10px;
    font-size: 12px;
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
