<script>
  import { onMount, untrack } from 'svelte'
  import { shut, cancel, tick } from './lib/motion.js'
  import { api } from './lib/api.js'
  import { s, fmtIDR, fmtNum, notify, TZ, loadAssets } from './lib/store.svelte.js'

  /** starts from the Transaksi list's filters; the sheet's own choices don't touch the list */
  let { month, category, chips, onclose } = $props()

  let dialog
  // starts on the month on screen, even while the list is searching
  const lastDay = (m) => m + '-' + String(new Date(Date.UTC(+m.slice(0, 4), +m.slice(5), 0)).getUTCDate()).padStart(2, '0')
  const [m0, c0] = untrack(() => [month, category]) // seeds only; later list changes don't move the sheet
  // date presets, relative to the month the list was showing (a "YYYY-MM" in TZ already)
  const y0 = m0.slice(0, 4)
  const prev = new Date(Date.UTC(+y0, +m0.slice(5) - 2, 1)).toISOString().slice(0, 7)
  const presets = [
    ['Bulan ini', m0 + '-01', lastDay(m0)],
    ['Bulan lalu', prev + '-01', lastDay(prev)],
    ['Tahun ini', y0 + '-01-01', y0 + '-12-31'],
    ['Semua tanggal', '', ''],
  ]
  let from = $state(presets[0][1])
  let to = $state(presets[0][2])
  let cats = $state(c0 ? [c0] : []) // empty = every category
  let accts = $state([]) // empty = every asset
  const flip = (list, name) => (list.includes(name) ? list.filter((c) => c !== name) : [...list, name])
  // the user's bank and e-wallet assets (Mandiri, BCA, GoPay, ...), one chip per name
  const MONEY = new Set(['bank', 'ewallet'])
  const assets = $derived([...new Map(s.portfolio.assets.filter((a) => MONEY.has(a.kind)).map((a) => [a.name.trim().toLowerCase(), a.name.trim()])).values()])

  const bad = $derived(!!from && !!to && from > to)
  const filtered = $derived(!!(from || to || cats.length || accts.length))
  const reset = () => ((from = to = ''), (cats = []), (accts = []))
  const query = $derived.by(() => {
    const p = new URLSearchParams()
    if (from) p.set('from', from)
    if (to) p.set('to', to)
    for (const c of cats) p.append('category', c)
    for (const a of accts) p.append('account', a)
    return '?' + p
  })
  let info = $state(null) // { count, first, last, in, out, file } from GET /api/export
  let busy = $state(false) // the last result stays on screen (dimmed) while the next one loads, so nothing jumps
  $effect(() => {
    const qs = query
    busy = !bad
    if (bad) return
    api('/export' + qs)
      .then((r) => qs === query && (info = r))
      .catch(() => {})
      .finally(() => qs === query && (busy = false))
  })
  onMount(() => {
    dialog.showModal()
    if (!s.portfolio.assets.length) loadAssets()
  })

  const ok = $derived(!!info?.count && !bad)
  const fmtRange = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric', timeZone: TZ })
  const range = (a, b) => fmtRange.formatRange(new Date(a), new Date(b))
  const flows = (r) => [r.in && `Masuk ${fmtIDR.format(r.in)}`, r.out && `Keluar ${fmtIDR.format(r.out)}`].filter(Boolean).join(' · ') || 'Hanya transfer'
  const done = () => {
    notify(`Mengunduh ${fmtNum.format(info.count)} transaksi…`)
    shut(dialog)
  }
</script>

<dialog class="sheet" bind:this={dialog} oncancel={cancel} onclose={onclose} onclick={(e) => e.target === dialog && shut(dialog)}>
  <form onsubmit={(e) => e.preventDefault()}>
    <div class="head">
      <h2>Ekspor ke Excel</h2>
      <!-- always in the layout, only shown with a filter on, so nothing shifts -->
      <button type="button" class="link" class:off={!filtered} inert={!filtered} aria-hidden={!filtered} onclick={reset}>Reset semua</button>
    </div>

    <div class="chips scroll" role="group" aria-label="Rentang tanggal">
      {#each presets as [name, a, b]}
        <button type="button" aria-pressed={from === a && to === b} onclick={() => ((from = a), (to = b))}>{name}</button>
      {/each}
    </div>
    <div class="two">
      <label>Dari tanggal <input type="date" bind:value={from} max={to || undefined} aria-invalid={bad} /></label>
      <label>Sampai tanggal <input type="date" bind:value={to} min={from || undefined} aria-invalid={bad} /></label>
    </div>
    <fieldset>
      <legend>Kategori<span>{cats.length ? ` · ${cats.length} dipilih` : ''}</span></legend>
      <div class="chips scroll">
        <button type="button" aria-pressed={!cats.length} onclick={() => (cats = [])}>Semua kategori</button>
        {#each chips as name}
          <button type="button" aria-pressed={cats.includes(name)} onclick={() => (cats = flip(cats, name))}>{name}</button>
        {/each}
      </div>
    </fieldset>

    {#if assets.length}
      <fieldset>
        <legend>Aset<span>{accts.length ? ` · ${accts.length} dipilih` : ''}</span></legend>
        <div class="chips scroll">
          <button type="button" aria-pressed={!accts.length} onclick={() => (accts = [])}>Semua aset</button>
          {#each assets as name}
            <button type="button" aria-pressed={accts.includes(name)} onclick={() => (accts = flip(accts, name))}>{name}</button>
          {/each}
        </div>
      </fieldset>
    {/if}

    <!-- fixed height: switching filters changes the numbers here, never the sheet's size -->
    <section class="sum" class:busy aria-live="polite">
      <h3>Isi file</h3>
      {#if bad}
        <p class="count err" role="alert">“Dari tanggal” setelah “Sampai tanggal”</p>
        <p class="muted">Perbaiki tanggal untuk melihat isi file.</p>
        <button type="button" class="link swap" onclick={() => ([from, to] = [to, from])}>Tukar tanggal</button>
      {:else if !info}
        <p class="count">…</p>
        <p class="muted">Menghitung…</p>
      {:else if info.count}
        {#key info.count}<p class="count tk" in:tick>{fmtNum.format(info.count)} transaksi</p>{/key}
        <p class="muted">{range(info.first, info.last)}</p>
        <p class="muted">{flows(info)}</p>
        <p class="file" title={info.file}>{info.file}</p>
      {:else}
        <p class="count">Tidak ada transaksi yang cocok</p>
        <p class="muted">Ubah tanggal, kategori atau aset.</p>
      {/if}
    </section>

    <div class="actions">
      <button type="button" onclick={() => shut(dialog)}>Batal</button>
      <!-- one real link so the browser downloads it; disabled = no href, never swapped for a button -->
      <a
        class="primary"
        role={ok ? undefined : 'link'}
        href={ok ? 'api/export.xlsx' + query : undefined}
        download={ok ? info.file : undefined}
        aria-disabled={!ok}
        onclick={(e) => (ok ? done() : e.preventDefault())}>{ok ? `Unduh ${fmtNum.format(info.count)} transaksi` : 'Unduh'}</a
      >
    </div>
  </form>
</dialog>

<style>
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
  }
  .head .off {
    visibility: hidden;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
  }
  .swap {
    justify-self: start;
    margin-top: 4px;
  }
  .sum {
    display: grid;
    align-content: start;
    gap: 2px;
    height: 136px;
    padding: 12px 14px;
    border-radius: var(--radius);
    background: var(--surface);
  }
  .sum > * {
    transition: opacity var(--t-state);
  }
  .sum.busy > * {
    opacity: 0.55;
  }
  fieldset {
    display: grid;
    gap: 4px;
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  /* same look as .sheet label in the other sheets */
  legend,
  h3 {
    margin: 0;
    padding: 0 0 4px;
    font-size: 13px;
    font-weight: 400;
    color: var(--muted);
  }
  input[aria-invalid='true'] {
    border-color: var(--out);
  }
  p {
    margin: 0;
  }
  .count.err {
    color: var(--out);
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
    margin-top: 4px;
    line-height: 18px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* Batal/Unduh stay on screen on short phones: the sheet scrolls above them */
  .actions {
    position: sticky;
    bottom: 0;
    z-index: 1;
    margin: 0 -16px calc(-16px - env(safe-area-inset-bottom));
    padding: 12px 16px calc(16px + env(safe-area-inset-bottom));
    background: var(--bg);
  }
  .actions a {
    min-width: 190px;
    justify-content: center;
    text-align: center;
  }
</style>
