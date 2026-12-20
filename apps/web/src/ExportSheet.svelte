<script>
  import { onMount } from 'svelte'
  import { shut, cancel } from './lib/motion.js'
  import { api } from './lib/api.js'
  import { fmtIDR, fmtMonth, fmtNum, notify, TZ } from './lib/store.svelte.js'

  /** the Transaksi list's filters: q searches every month, so month is ignored then */
  let { month, category, q, onclose } = $props()

  let dialog
  let all = $state(false)
  let info = $state(null) // { count, first, last, out, file } from GET /api/export
  const query = $derived(all ? '' : '?' + new URLSearchParams({ ...(q ? { q } : { month }), ...(category && { category }) }))
  $effect(() => {
    const qs = query
    info = null
    api('/export' + qs).then((r) => qs === query && (info = r)).catch(() => {})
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
      <section>
        <h3>Filter yang dipakai</h3>
        <dl>
          <dt>Periode</dt>
          <dd>{#if q}Semua bulan<small>Pencarian selalu mencari di semua bulan</small>{:else}{fmtMonth(month)}{/if}</dd>
          <dt>Kategori</dt>
          <dd>{category || 'Semua'}</dd>
          <dt>Pencarian</dt>
          <dd>{q ? `“${q}”` : 'Tidak ada'}</dd>
        </dl>
      </section>
    {/if}

    {#if !info}
      <p class="muted">Menghitung…</p>
    {:else if info.count}
      <section>
        <h3>Isi file</h3>
        <p class="count">{fmtNum.format(info.count)} transaksi</p>
        <p class="muted">
          {range(info.first, info.last)} · {all ? 'semua bulan dan kategori' : `Keluar ${fmtIDR.format(info.out)}`}
        </p>
        {#if q && info.count > 200}
          <p class="note">Daftar di layar hanya menampilkan 200 hasil. File berisi semua {fmtNum.format(info.count)} transaksi yang cocok.</p>
        {/if}
        <p class="file">{info.file}</p>
      </section>
    {:else}
      <section>
        <p class="count">Tidak ada transaksi yang cocok</p>
        <p class="muted">Ubah filter di halaman Transaksi, atau pilih Semua transaksi.</p>
      </section>
    {/if}

    <div class="actions">
      <button type="button" onclick={() => shut(dialog)}>Batal</button>
      {#if info?.count}
        <a class="dl" href={'api/export.xlsx' + query} download={info.file} onclick={done}>Unduh {fmtNum.format(info.count)} transaksi</a>
      {:else}
        <button class="primary" disabled>Unduh</button>
      {/if}
    </div>
  </form>
</dialog>

<style>
  h3 {
    margin: 0 0 6px;
    font-size: 13px;
    font-weight: 600;
    color: var(--muted);
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 6px 16px;
    margin: 0;
    font-size: 14px;
  }
  dt {
    color: var(--muted);
  }
  dd {
    margin: 0;
    text-align: right;
  }
  dd small {
    display: block;
    color: var(--muted);
    font-size: 12px;
  }
  p {
    margin: 0;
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
