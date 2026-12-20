<script>
  import { onMount, untrack } from 'svelte'
  import { shut, cancel, tick } from './lib/motion.js'
  import { api } from './lib/api.js'
  import { s, fmtIDR, fmtNum, notify, TZ, loadAssets } from './lib/store.svelte.js'

  /** starts from the Transaksi list's filters; the sheet's own choices don't touch the list */
  let { month, category, chips, onclose } = $props()

  let dialog
  let all = $state(false)
  // starts on the month on screen, even while the list is searching
  const lastDay = (m) => m + '-' + new Date(Date.UTC(+m.slice(0, 4), +m.slice(5), 0)).getUTCDate()
  const [m0, c0] = untrack(() => [month, category]) // seeds only; later list changes don't move the sheet
  let from = $state(m0 + '-01')
  let to = $state(lastDay(m0))
  let cats = $state(c0 ? [c0] : []) // empty = every category
  let accts = $state([]) // empty = every asset
  const flip = (list, name) => (list.includes(name) ? list.filter((c) => c !== name) : [...list, name])
  // the user's bank and e-wallet assets (Mandiri, BCA, GoPay, ...), one chip per name
  const MONEY = new Set(['bank', 'ewallet'])
  const assets = $derived([...new Map(s.portfolio.assets.filter((a) => MONEY.has(a.kind)).map((a) => [a.name.trim().toLowerCase(), a.name.trim()])).values()])

  const bad = $derived(!all && !!from && !!to && from > to)
  const query = $derived.by(() => {
    if (all) return ''
    const p = new URLSearchParams()
    if (from) p.set('from', from)
    if (to) p.set('to', to)
    for (const c of cats) p.append('category', c)
    for (const a of accts) p.append('account', a)
    return '?' + p
  })
  let info = $state(null) // { count, first, last, out, file } from GET /api/export
  let busy = $state(false) // the last result stays on screen (dimmed) while the next one loads, so nothing jumps
  $effect(() => {
    const qs = query
    if (bad) return
    busy = true
    api('/export' + qs)
      .then((r) => qs === query && (info = r))
      .catch(() => {})
      .finally(() => qs === query && (busy = false))
  })
  onMount(() => {
    dialog.showModal()
    if (!s.portfolio.assets.length) loadAssets()
  })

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

    <div class="filters" inert={all}>
      <fieldset>
        <legend>Tanggal</legend>
        <div class="two">
          <label>Dari <input type="date" bind:value={from} max={to || undefined} aria-invalid={bad} /></label>
          <label>Sampai <input type="date" bind:value={to} min={from || undefined} aria-invalid={bad} /></label>
        </div>
        <div class="note">
          {#if bad}
            <p class="err" role="alert">"Dari" harus sebelum atau sama dengan "Sampai".</p>
          {:else if from || to}
            <button type="button" class="link" onclick={() => (from = to = '')}>Semua tanggal</button>
          {:else}
            <p class="muted">Semua tanggal</p>
          {/if}
        </div>
      </fieldset>

      <fieldset>
        <legend>Kategori <span class="n">{cats.length ? `· ${cats.length} dipilih` : ''}</span></legend>
        <div class="chips">
          <button type="button" aria-pressed={!cats.length} onclick={() => (cats = [])}>Semua</button>
          {#each chips as name}
            <button type="button" aria-pressed={cats.includes(name)} onclick={() => (cats = flip(cats, name))}>{name}</button>
          {/each}
        </div>
      </fieldset>

      {#if assets.length}
        <fieldset>
          <legend>Aset <span class="n">{accts.length ? `· ${accts.length} dipilih` : ''}</span></legend>
          <div class="chips">
            <button type="button" aria-pressed={!accts.length} onclick={() => (accts = [])}>Semua aset</button>
            {#each assets as name}
              <button type="button" aria-pressed={accts.includes(name)} onclick={() => (accts = flip(accts, name))}>{name}</button>
            {/each}
          </div>
        </fieldset>
      {/if}
    </div>

    <!-- fixed height: switching filters changes the numbers here, never the sheet's size -->
    <section class="sum" class:busy={busy || bad} aria-live="polite">
      <h3>Isi file</h3>
      {#if bad}
        <p class="count">–</p>
        <p class="muted">Perbaiki tanggal untuk melihat isi file.</p>
      {:else if !info}
        <p class="count">…</p>
        <p class="muted">Menghitung…</p>
      {:else if info.count}
        {#key info.count}<p class="count tk" in:tick>{fmtNum.format(info.count)} transaksi</p>{/key}
        <p class="muted">
          {range(info.first, info.last)} · {all ? 'semua bulan dan kategori' : `Keluar ${fmtIDR.format(info.out)}`}
        </p>
        <p class="file">{info.file}</p>
      {:else}
        <p class="count">Tidak ada transaksi yang cocok</p>
        <p class="muted">Ubah tanggal, kategori atau aset, atau pilih Semua transaksi.</p>
      {/if}
    </section>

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
  .filters {
    display: grid;
    gap: inherit;
    transition: opacity var(--t-state);
  }
  .filters[inert] {
    opacity: 0.4;
  }
  /* one line, always there: the error, the reset link and "Semua tanggal" take turns in it */
  .note {
    min-height: 20px;
    display: grid;
    align-items: center;
  }
  legend .n {
    font-weight: 400;
  }
  .sum {
    min-height: 96px;
    transition: opacity var(--t-state);
  }
  .sum.busy {
    opacity: 0.55;
  }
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
