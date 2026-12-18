<script>
  import { onMount } from 'svelte'
  import { shut, cancel } from './lib/motion.js'
  import { s, fmtNum, CURRENCIES, DAYS, MONTHS, act, loadAssets } from './lib/store.svelte.js'

  /** rec = undefined → add, otherwise edit */
  let { rec, onclose } = $props()

  let dialog
  let type = $state(rec?.type ?? 'out')
  let category = $state(rec?.category ?? 'Tagihan')
  let merchant = $state(rec?.merchant ?? '')
  let currency = $state(rec?.currency ?? 'IDR')
  let orig = $state(rec?.orig_amount ?? '')
  let amountText = $state(rec?.amount ? fmtNum.format(rec.amount) : '')
  let freq = $state(rec?.freq ?? 'monthly')
  let next = $state(rec?.next_date ?? new Date(Date.now() + 7 * 3600e3).toISOString().slice(0, 10))
  let auto = $state(rec?.auto ?? false)
  let mask = $state(rec?.mask ?? 0)
  const toggle = (i) => (mask ^= 1 << i)
  const WEEK = [1, 2, 3, 4, 5, 6, 0] // Senin dulu
  let note = $state(rec?.note ?? '')
  let account = $state(rec?.account ?? '')
  let toAccount = $state(rec?.to_account ?? '')

  const foreign = $derived(currency !== 'IDR')
  const amount = $derived(Number(amountText.replace(/\D/g, '')))
  const cats = $derived(s.categories.filter((c) => c.type === type))
  $effect(() => {
    if (cats.length && !cats.some((c) => c.name === category)) category = cats[0].name
  })
  onMount(() => {
    dialog.showModal()
    if (!s.portfolio.assets.length) loadAssets() // account suggestions
  })

  async function save(e) {
    e.preventDefault()
    const body = { type, category, merchant, currency, freq, next_date: next, auto, note, account, to_account: type === 'transfer' ? toAccount : '', amount: foreign ? 0 : amount, mask: freq === 'yearly' ? 0 : mask }
    if (foreign) body.orig_amount = Number(orig)
    if (await act(rec ? `/recurring/${rec.id}` : '/recurring', rec ? 'PATCH' : 'POST', body)) shut(dialog)
  }
  async function del() {
    if (await act(`/recurring/${rec.id}`, 'DELETE')) shut(dialog)
  }
</script>

<dialog class="sheet" bind:this={dialog} oncancel={cancel} onclose={onclose} onclick={(e) => e.target === dialog && shut(dialog)}>
  <form onsubmit={save}>
    <h2>{rec ? 'Edit transaksi berulang' : 'Transaksi berulang baru'}</h2>
    <div class="types seg">
      {#each [['out', 'Keluar'], ['in', 'Masuk'], ['transfer', 'Transfer']] as [v, label]}
        <button type="button" aria-pressed={type === v} onclick={() => (type = v)}>{label}</button>
      {/each}
    </div>
    <label>Nama <input bind:value={merchant} placeholder={type === 'transfer' ? 'mis. Cicilan SPayLater' : 'mis. Claude Pro, Gaji, Internet'} required autocomplete="off" /></label>
    <div class="two">
      <label>{type === 'transfer' ? 'Dari akun' : 'Akun'}
        <input bind:value={account} list="rec-accounts" autocomplete="off" placeholder="mis. Jago" />
      </label>
      {#if type === 'transfer'}
        <label>Ke akun
          <input bind:value={toAccount} list="rec-accounts" autocomplete="off" placeholder="mis. SPayLater" required />
        </label>
      {/if}
    </div>
    <datalist id="rec-accounts">
      {#each s.portfolio.assets as a}<option value={a.name}></option>{/each}
    </datalist>
    <div class="two">
      <label>Mata uang
        <select bind:value={currency}>{#each CURRENCIES as c}<option>{c}</option>{/each}</select>
      </label>
      {#if foreign}
        <label>Nominal {currency}
          <input type="number" inputmode="decimal" step="any" min="0" bind:value={orig} required />
        </label>
      {:else}
        <label>Nominal
          <input inputmode="numeric" value={amountText} required placeholder="0"
            oninput={(e) => { const n = e.currentTarget.value.replace(/\D/g, ''); amountText = n ? fmtNum.format(Number(n)) : '' }} />
        </label>
      {/if}
    </div>
    <div class="two">
      <label>Kategori
        <select bind:value={category}>{#each cats as c}<option value={c.name}>{c.name}</option>{/each}</select>
      </label>
      <label>Ulangi
        <select bind:value={freq} onchange={() => (mask = 0)}>
          <option value="weekly">Tiap minggu</option>
          <option value="monthly">Tiap bulan</option>
          <option value="yearly">Tiap tahun</option>
        </select>
      </label>
    </div>
    <label>Tanggal berikutnya <input type="date" bind:value={next} required /></label>
    {#if freq === 'weekly'}
      <div class="pick">
        <span>Hari</span>
        <div class="chips">
          {#each WEEK as i}<button type="button" aria-pressed={!!(mask & (1 << i))} onclick={() => toggle(i)}>{DAYS[i]}</button>{/each}
          <button type="button" class="preset" onclick={() => (mask = 62)}>Hari kerja</button>
        </div>
        <small>{mask ? 'Libur atau WFH: tekan Lewati di Budget (catat manual) atau hapus transaksinya (otomatis).' : 'Kosong = tiap 7 hari dari tanggal berikutnya.'}</small>
      </div>
    {:else if freq === 'monthly'}
      <div class="pick">
        <span>Bulan</span>
        <div class="chips">
          {#each MONTHS as m, i}<button type="button" aria-pressed={!!(mask & (1 << i))} onclick={() => toggle(i)}>{m}</button>{/each}
        </div>
        <small>Di tanggal yang sama dengan "Tanggal berikutnya". Kosong = tiap bulan.</small>
      </div>
    {/if}
    <label class="check">
      <input type="checkbox" bind:checked={auto} />
      <span>Catat otomatis di tanggalnya<br /><small>Matikan kalau transaksinya sudah tercatat dari email bank, biar tidak dobel.</small></span>
    </label>
    <label>Catatan <input bind:value={note} autocomplete="off" /></label>
    <div class="actions">
      {#if rec}<button type="button" class="danger" onclick={del}>Hapus</button>{/if}
      <button type="button" onclick={() => shut(dialog)}>Batal</button>
      <button class="primary">Simpan</button>
    </div>
  </form>
</dialog>

<style>
  .pick {
    display: grid;
    gap: 6px;
    font-size: 13px;
    color: var(--muted);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips button {
    padding: 6px 10px;
    font-size: 13px;
    border-radius: 999px;
  }
  .chips [aria-pressed='true'] {
    background: var(--accent);
    color: var(--on-accent);
    border-color: var(--accent);
  }
  .chips .preset {
    color: var(--muted);
  }
  .check {
    grid-template-columns: auto 1fr;
    align-items: start;
    gap: 10px;
    color: var(--text);
    font-size: 14px;
  }
  .check input {
    width: 20px;
    height: 20px;
    margin: 0;
  }
  .check small {
    color: var(--muted);
  }
</style>
