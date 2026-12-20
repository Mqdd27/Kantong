<script>
  import { onMount } from 'svelte'
  import { shut, cancel } from './lib/motion.js'
  import { api } from './lib/api.js'
  import { fmtIDR, fmtNum, notify, TZ } from './lib/store.svelte.js'

  /** starts from the Transaksi list's filters; the sheet's own choices don't touch the list */
  let { month, category, q, chips, onclose } = $props()

  let dialog
  let all = $state(false)
  // a search spans every month, so it starts with no dates; otherwise the month on screen
  const lastDay = (m) => m + '-' + new Date(Date.UTC(+m.slice(0, 4), +m.slice(5), 0)).getUTCDate()
  let from = $state(q ? '' : month + '-01')
  let to = $state(q ? '' : lastDay(month))
  let cats = $state(category ? [category] : []) // empty = every category
  let useQ = $state(!!q)
  const toggle = (name) => (cats = cats.includes(name) ? cats.filter((c) => c !== name) : [...cats, name])

  const bad = $derived(!all && !!from && !!to && from > to)
  const query = $derived.by(() => {
    if (all) return ''
    const p = new URLSearchParams()
    if (useQ && q) p.set('q', q)
    if (from) p.set('from', from)
    if (to) p.set('to', to)
    for (const c of cats) p.append('category', c)
    return '?' + p
  })
  let info = $state(null) // { count, first, last, out, file } from GET /api/export
  $effect(() => {
    const qs = query
    info = null
    if (!bad) api('/export' + qs).then((r) => qs === query && (info = r)).catch(() => {})
  })
  onMount(() => dialog.showModal())

  const fmtRange = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric', timeZone: TZ })
  const range = (a, b) => fmtRange.formatRange(new Date(a), new Date(b))
  const done = () => {
    notify(`${fmtNum.format(info.count)} transaksi diunduh · ${info.file}`)
    shut(dialog)
  }
</script>

<dialog class="sheet" bind:this={dialog} oncancel={cancel} onclose={onclose} onclick={(e) => e.target === dialog && shut(dialog)}>
  <form onsubmit={(e) => e.preventDefault()}>
    <h2>Ekspor ke Excel</h2>
    <div class="seg">
      <button type="button" aria-pressed={!all} onclick={() => (all = false)}>Sesuai filter</button>
      <button type="button" aria-pressed={all} onclick={() => (all = true)}>Semua transaksi</button>
    </div>

    {#if !all}
      <fieldset>
        <legend>Tanggal</legend>
        <div class="two">
          <label>Dari <input type="date" bind:value={from} max={to || undefined} aria-invalid={bad} /></label>
          <label>Sampai <input type="date" bind:value={to} min={from || undefined} aria-invalid={bad} /></label>
        </div>
        {#if bad}
          <p class="err" role="alert">Tanggal "Dari" harus sebelum atau sama dengan "Sampai".</p>
        {:else if from || to}
          <button type="button" class="link" onclick={() => (from = to = '')}>Semua tanggal</button>
        {:else}
          <p class="muted">Semua tanggal</p>
        {/if}
      </fieldset>

      <fieldset>
        <legend>Kategori{cats.length ? ` · ${cats.length} dipilih` : ''}</legend>
        <div class="chips">
          <button type="button" aria-pressed={!cats.length} onclick={() => (cats = [])}>Semua</button>
          {#each chips as name}
            <button type="button" aria-pressed={cats.includes(name)} onclick={() => toggle(name)}>{name}</button>
          {/each}
        </div>
      </fieldset>

      {#if q}
        <label class="check">
          <input type="checkbox" bind:checked={useQ} />
          <span>Hanya yang cocok dengan pencarian “{q}”</span>
        </label>
      {/if}
    {/if}

    {#if bad}
      <p class="muted">Perbaiki tanggal untuk melihat isi file.</p>
    {:else if !info}
      <p class="muted">Menghitung…</p>
    {:else if info.count}
      <section>
        <h3>Isi file</h3>
        <p class="count">{fmtNum.format(info.count)} transaksi</p>
        <p class="muted">
          {range(info.first, info.last)} · {all ? 'semua bulan dan kategori' : `Keluar ${fmtIDR.format(info.out)}`}
        </p>
        {#if useQ && q && info.count > 200}
          <p class="note">Daftar di layar hanya menampilkan 200 hasil. File berisi semua {fmtNum.format(info.count)} transaksi yang cocok.</p>
        {/if}
        <p class="file">{info.file}</p>
      </section>
    {:else}
      <section>
        <p class="count">Tidak ada transaksi yang cocok</p>
        <p class="muted">Ubah tanggal atau kategori, atau pilih Semua transaksi.</p>
      </section>
    {/if}

    <div class="actions">
      <button type="button" onclick={() => shut(dialog)}>Batal</button>
      {#if info?.count && !bad}
        <a class="dl" href={'api/export.xlsx' + query} download={info.file} onclick={done}>Unduh {fmtNum.format(info.count)} transaksi</a>
      {:else}
        <button class="primary" disabled>Unduh</button>
      {/if}
    </div>
  </form>
</dialog>

<style>
  fieldset {
    display: grid;
    gap: 8px;
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend,
  h3 {
    margin: 0 0 6px;
    padding: 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--muted);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips button {
    padding: 6px 12px;
    border-radius: 999px;
    font-size: 13px;
  }
  .chips [aria-pressed='true'] {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 12%, var(--surface));
    color: var(--accent);
    font-weight: 600;
  }
  .link {
    justify-self: start;
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font-size: 13px;
  }
  .check {
    grid-template-columns: auto 1fr;
    align-items: center;
    gap: 10px;
    color: var(--text);
    font-size: 14px;
  }
  input[aria-invalid='true'] {
    border-color: var(--out);
  }
  p {
    margin: 0;
  }
  .err {
    color: var(--out);
    font-size: 13px;
  }
  .count {
    font-size: 16px;
    font-weight: 600;
  }
  .muted,
  .file {
    color: var(--muted);
    font-size: 13px;
  }
  .file {
    margin-top: 6px;
    font-family: ui-monospace, monospace;
    overflow-wrap: anywhere;
  }
  .note {
    margin-top: 8px;
    padding: 8px 10px;
    border-radius: 8px;
    background: color-mix(in srgb, var(--accent) 10%, var(--surface));
    font-size: 13px;
  }
  /* a real link so the browser downloads it; looks like button.primary */
  .dl {
    display: inline-flex;
    align-items: center;
    padding: 10px 16px;
    border: 1px solid var(--accent);
    border-radius: 12px;
    background: var(--accent);
    color: var(--on-accent);
    font-weight: 600;
    text-decoration: none;
  }
</style>
