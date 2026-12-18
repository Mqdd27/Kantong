<script>
  import { onMount } from 'svelte'
  import { shut, cancel, rise, reveal } from './lib/motion.js'
  import { api } from './lib/api.js'
  import { s, fmtNum, fmtIDR, CURRENCIES, jakartaLocal, createTx, updateTx, deleteTx, addRule, loadAssets, act, addCategory, sendReceipt } from './lib/store.svelte.js'
  import Icon from './Icon.svelte'

  /** tx = undefined → add, otherwise edit */
  let { tx, onclose } = $props()

  let dialog
  let type = $state(tx?.type ?? 'out')
  let category = $state(tx?.category ?? '')
  let merchant = $state(tx?.merchant ?? '')
  let note = $state(tx?.note ?? '')
  let account = $state(tx?.account ?? '')
  let toAccount = $state(tx?.to_account ?? '')
  let amountText = $state(tx ? fmtNum.format(tx.amount) : '')
  let currency = $state(tx?.currency ?? 'IDR')
  let orig = $state(tx?.orig_amount ?? '')
  const foreign = $derived(currency !== 'IDR')
  const assetOf = (name) => s.portfolio.assets.find((a) => a.name.toLowerCase() === name.trim().toLowerCase())
  const assetCur = (name) => assetOf(name)?.currency
  // money moved into/out of an investment asset (buying coins, funds, bonds) is a transfer filed under Investasi
  const INVEST = new Set(['stock', 'bond', 'sbn', 'mutual_fund', 'gold', 'crypto'])
  function investCategory() {
    if (type === 'transfer' && [account, toAccount].some((n) => INVEST.has(assetOf(n)?.kind)) && cats.some((c) => c.name === 'Investasi')) category = 'Investasi'
  }
  // currency exchange: the destination asset holds another currency, so ask what it received
  const toCur = $derived(type === 'transfer' && assetCur(toAccount))
  const exchange = $derived(!!toCur && toCur !== currency)
  // selling a coin (or foreign cash) into a rupiah account: what it received is the IDR amount
  const sell = $derived(exchange && foreign && toCur === 'IDR')
  let toAmt = $state(tx?.to_amount ?? '')
  // buying a coin with rupiah: the coins may be left empty, the server takes the Indodax price at that time
  const coinBuy = $derived(exchange && !foreign && !CURRENCIES.includes(toCur))
  let price = $state(null) // IDR per coin at `when`, for the preview
  $effect(() => {
    price = null
    if (!coinBuy) return
    const at = when + ':00+07:00', cur = toCur
    api(`/fx?currency=${cur}&at=${encodeURIComponent(at)}`).then((r) => { if (at === when + ':00+07:00' && cur === toCur) price = r.idr }, () => {})
  })
  let when = $state(tx ? jakartaLocal(new Date(tx.occurred_at)) : jakartaLocal())

  const cats = $derived(s.categories.filter((c) => c.type === type))
  const corrected = $derived(tx && merchant.trim() && (category !== tx.category || type !== tx.type))
  let always = $state(false)
  let adding = $state(false)
  let newCat = $state('')
  let newCatErr = $state('')
  let newCatBusy = $state(false)
  async function createCat() {
    const name = newCat.trim()
    if (!name || newCatBusy) return
    newCatBusy = true
    const r = await addCategory(name, type)
    newCatBusy = false
    if (r.category) {
      category = r.category.name
      adding = false
      newCat = ''
      newCatErr = ''
    } else {
      newCatErr = r.error
    }
  }
  const closeNewCat = () => ((adding = false), (newCat = ''), (newCatErr = ''))
  const amount = $derived(Number(amountText.replace(/\D/g, '')))

  $effect(() => {
    if (cats.length && !cats.some((c) => c.name === category)) category = cats[0].name
  })

  onMount(() => {
    dialog.showModal()
    if (!s.portfolio.assets.length) loadAssets() // account suggestions
  })

  function onAmount(e) {
    const n = e.currentTarget.value.replace(/\D/g, '')
    amountText = n ? fmtNum.format(Number(n)) : ''
  }

  function save(e) {
    e.preventDefault()
    if (foreign ? !(orig > 0) : !amount) return
    if (exchange && !coinBuy && !(toAmt > 0)) return
    const fields = { occurred_at: when + ':00+07:00', type, category, merchant, note, currency, account, to_account: type === 'transfer' ? toAccount : '' }
    if (foreign) fields.orig_amount = Number(orig)
    if (exchange) Object.assign(fields, toAmt > 0 ? { to_currency: toCur, to_amount: Number(toAmt) } : { to_currency: toCur })
    else if (tx?.to_currency) fields.to_currency = '' // no longer an exchange
    if (sell) fields.amount = Number(toAmt)
    else if (amount) fields.amount = amount // foreign + empty IDR: server converts at that day's rate
    if (corrected && always) addRule(merchant, type, category)
    if (tx) updateTx(tx.id, { ...fields, needs_review: false })
    else createTx({ ...fields, source: 'manual' })
    shut(dialog)
  }

  function del() {
    deleteTx(tx.id)
    shut(dialog)
  }

  // ---- split: one payment over several categories (IDR in/out only) ----
  const canSplit = $derived(tx && tx.type !== 'transfer' && (tx.currency ?? 'IDR') === 'IDR')
  const group = $derived(tx?.split_of ? s.txs.filter((x) => x.split_of === tx.split_of).sort((a, b) => a.id - b.id) : tx ? [tx] : [])
  const total = $derived(group.reduce((n, x) => n + x.amount, 0))
  let splitting = $state(false)
  let parts = $state([])
  function startSplit() {
    parts = group.map((x) => ({ category: x.category, amount: fmtNum.format(x.amount), note: x.note }))
    if (parts.length === 1) parts.push({ category: cats.find((c) => c.name !== tx.category)?.name ?? tx.category, amount: '', note: '' })
    splitting = true
  }
  const num = (t) => Number(String(t).replace(/\D/g, ''))
  const left = $derived(total - parts.reduce((n, p) => n + num(p.amount), 0))
  const typeAmount = (p, e) => { const n = e.currentTarget.value.replace(/\D/g, ''); p.amount = n ? fmtNum.format(Number(n)) : '' }
  async function sendSplit(list) {
    if (await act(`/transactions/${tx.id}/split`, 'POST', { parts: list })) shut(dialog)
  }
  function saveSplit(e) {
    e.preventDefault()
    if (left === 0) sendSplit(parts.filter((p) => num(p.amount)).map((p) => ({ category: p.category, amount: num(p.amount), note: p.note })))
  }
  const merge = () => sendSplit([{ category: group[0].category, amount: total, note: group[0].note }])
</script>

<dialog class="sheet" bind:this={dialog} oncancel={cancel} onclose={onclose} onclick={(e) => e.target === dialog && shut(dialog)}>
  {#if splitting}
  <form onsubmit={saveSplit} in:rise>
    <h2>Split · {tx.merchant || tx.category} {fmtIDR.format(total)}</h2>
    {#each parts as p, i}
      <div class="part" transition:reveal>
        <select bind:value={p.category} aria-label="Kategori bagian {i + 1}">
          {#each cats as c}<option value={c.name}>{c.name}</option>{/each}
        </select>
        <input inputmode="numeric" value={p.amount} oninput={(e) => typeAmount(p, e)} placeholder="0" aria-label="Nominal bagian {i + 1}" />
        <button type="button" class="x" aria-label="Hapus bagian {i + 1}" disabled={parts.length < 2} onclick={() => parts.splice(i, 1)}>×</button>
        <input class="pnote" bind:value={p.note} placeholder="catatan (opsional)" autocomplete="off" aria-label="Catatan bagian {i + 1}" />
      </div>
    {/each}
    <div class="sum">
      <button type="button" onclick={() => parts.push({ category: cats[0]?.name ?? '', amount: left > 0 ? fmtNum.format(left) : '', note: '' })}>+ Bagian</button>
      <span class:bad={left !== 0}>{left === 0 ? 'Pas' : left > 0 ? `Sisa ${fmtIDR.format(left)}` : `Lebih ${fmtIDR.format(-left)}`}</span>
    </div>
    <div class="actions">
      {#if tx.split_of}<button type="button" onclick={merge}>Gabung lagi</button>{/if}
      <button type="button" onclick={() => (splitting = false)}>Kembali</button>
      <button class="primary" disabled={left !== 0}>Simpan split</button>
    </div>
  </form>
  {:else}
  <form onsubmit={save} in:rise>
    <h2>{tx ? 'Edit transaksi' : 'Tambah transaksi'}</h2>

    {#if !tx && s.chat}
      <!-- same flow as sharing a photo from Android: Hermes records it, the sheet can close right away -->
      <label class="scan">
        <span class="avatar sm chip"><Icon name="receipt" size={18} /></span>
        <span class="txt"><b>Foto struk</b><span>Hermes yang mencatat untukmu</span></span>
        <Icon name="right" size={18} />
        <input type="file" accept="image/*" onchange={(e) => { const f = e.currentTarget.files[0]; if (f) { shut(dialog); sendReceipt(f) } }} />
      </label>
      <p class="or" aria-hidden="true">atau isi manual</p>
    {/if}

    <div class="types seg">
      {#each [['out', 'Keluar'], ['in', 'Masuk'], ['transfer', 'Transfer']] as [v, label]}
        <button type="button" aria-pressed={type === v} onclick={() => (type = v)}>{label}</button>
      {/each}
    </div>

    <div class="amt">
      <label>Mata uang
        <select bind:value={currency} onchange={() => (amountText = '')}>
          {#each CURRENCIES.includes(currency) ? CURRENCIES : [...CURRENCIES, currency] as c}<option>{c}</option>{/each}
        </select>
      </label>
      {#if foreign}
        <label>Nominal {currency}
          <input type="number" inputmode="decimal" step="any" min="0" bind:value={orig} oninput={() => (amountText = '')} required />
        </label>
      {:else}
        <label>Nominal
          <input inputmode="numeric" value={amountText} oninput={onAmount} placeholder="0" required />
        </label>
      {/if}
    </div>
    {#if foreign && !sell}
      <label transition:reveal>Terpotong (Rp), kosongkan = pakai kurs hari itu
        <input inputmode="numeric" value={amountText} oninput={onAmount} placeholder="otomatis" />
      </label>
    {/if}
    <label>Kategori
      <select bind:value={category}>
        {#each cats as c}<option value={c.name}>{c.name}</option>{/each}
      </select>
    </label>
    {#if type !== 'transfer'}
      {#if adding}
        <div class="newcat" in:reveal>
          <input
            bind:value={newCat}
            maxlength="30"
            placeholder="Nama kategori baru"
            aria-label="Nama kategori baru"
            aria-invalid={newCatErr ? 'true' : undefined}
            aria-describedby={newCatErr ? 'newcat-err' : undefined}
            autocomplete="off"
            oninput={() => (newCatErr = '')}
            onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), createCat())}
          />
          <button type="button" class="primary" disabled={!newCat.trim() || newCatBusy} onclick={createCat}>Tambah</button>
          <button type="button" onclick={closeNewCat}>Batal</button>
        </div>
        {#if newCatErr}<p class="newcat-err" id="newcat-err" role="alert" transition:reveal>{newCatErr}</p>{/if}
      {:else}
        <button type="button" class="addcat" onclick={() => (adding = true)}>+ Kategori baru</button>
      {/if}
    {/if}
    <label>Merchant
      <input bind:value={merchant} autocomplete="off" />
    </label>
    {#if corrected}
      <label class="check" transition:reveal><input type="checkbox" bind:checked={always} /> Selalu kategorikan “{merchant.trim()}” sebagai {category}</label>
    {/if}
    <div class:two={type === 'transfer'}>
      <label>{type === 'transfer' ? 'Dari akun' : 'Akun'}
        <input bind:value={account} list="accounts" autocomplete="off" placeholder="mis. Jago"
          onchange={() => { const c = type === 'transfer' && assetCur(account); if (c && c !== currency) ((currency = c), (amountText = '')); investCategory() }} />
      </label>
      {#if type === 'transfer'}
        <label in:rise>Ke akun
          <input bind:value={toAccount} list="accounts" autocomplete="off" placeholder="kosong = ke orang lain" onchange={investCategory} />
        </label>
      {/if}
    </div>
    {#if coinBuy}
      <label transition:reveal>Diterima ({toCur}), kosongkan = pakai harga saat itu
        <input type="number" inputmode="decimal" step="any" min="0" bind:value={toAmt}
          placeholder={price && amount ? `≈ ${(amount / price).toLocaleString('id-ID', { maximumFractionDigits: 8 })}` : 'otomatis'} />
      </label>
      <small class="hint" aria-live="polite" transition:reveal>
        {toAmt > 0 && amount ? `Harga ${fmtIDR.format(amount / toAmt)}/${toCur}`
          : price ? `Harga Indodax saat itu ${fmtIDR.format(price)}/${toCur}`
          : 'Harga diambil dari Indodax sesuai tanggal & jam transaksi.'}
      </small>
    {:else if exchange}
      <label transition:reveal>Diterima ({toCur}){!foreign && amount && toAmt > 0 ? ` · kurs ${(amount / toAmt).toLocaleString('id-ID', { maximumFractionDigits: 2 })}`
        : sell && orig > 0 && toAmt > 0 ? ` · harga ${(toAmt / orig).toLocaleString('id-ID', { maximumFractionDigits: 2 })}/${currency}` : ''}
        <input type="number" inputmode="decimal" step="any" min="0" bind:value={toAmt} required />
      </label>
    {/if}
    <datalist id="accounts">
      {#each s.portfolio.assets as a}<option value={a.name}></option>{/each}
    </datalist>
    <label>Catatan
      <input bind:value={note} autocomplete="off" />
    </label>
    <label>Waktu
      <input type="datetime-local" bind:value={when} required />
    </label>

    <div class="actions">
      {#if tx}<button type="button" class="danger" onclick={del}>Hapus</button>{/if}
      {#if canSplit}<button type="button" onclick={startSplit}>{tx.split_of ? `Split (${group.length})` : 'Split'}</button>{/if}
      <button type="button" onclick={() => shut(dialog)}>Batal</button>
      <button class="primary" disabled={foreign ? !(orig > 0) : !amount}>Simpan</button>
    </div>
  </form>
  {/if}
</dialog>

<style>
  .scan {
    position: relative;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    border-radius: var(--radius);
    border: 1px solid color-mix(in srgb, var(--accent) 30%, var(--line));
    background: color-mix(in srgb, var(--accent) 8%, var(--surface));
    color: var(--text);
    cursor: pointer;
    transition: background 0.15s ease-out;
  }
  .scan:hover {
    background: color-mix(in srgb, var(--accent) 14%, var(--surface));
  }
  .scan:has(input:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .chip {
    color: var(--surface);
    background: var(--accent);
  }
  .scan input {
    position: absolute;
    inset: 0;
    opacity: 0;
    pointer-events: none;
  }
  .scan .txt {
    flex: 1;
    display: grid;
    gap: 1px;
    font-size: 14px;
  }
  .scan .txt span {
    color: var(--muted);
    font-size: 13px;
  }
  .or {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 0;
    color: var(--muted);
    font-size: 12px;
  }
  .or::before,
  .or::after {
    content: '';
    flex: 1;
    border-top: 1px solid var(--line);
  }
  .newcat {
    display: grid;
    grid-template-columns: 1fr auto auto;
    gap: 8px;
    align-items: center;
  }
  .newcat input[aria-invalid='true'],
  .newcat input[aria-invalid='true']:focus {
    border-color: var(--out);
    outline-color: var(--out);
  }
  .newcat-err {
    margin: 0;
    color: var(--out);
    font-size: 13px;
  }
  .addcat {
    justify-self: start;
    padding: 6px 12px;
    font-size: 14px;
  }
  .check {
    display: flex;
    gap: 8px;
    align-items: center;
    color: var(--text);
    font-size: 14px;
  }
  .hint {
    margin-top: -6px;
    font-size: 12px;
    color: var(--muted);
  }
  .amt {
    display: grid;
    grid-template-columns: 96px 1fr;
    gap: 8px;
  }
  .part {
    display: grid;
    grid-template-columns: 1fr 1fr 40px;
    gap: 6px;
    padding-bottom: 10px;
    border-bottom: 1px solid var(--line);
  }
  .part .pnote {
    grid-column: 1 / -1;
  }
  .x {
    padding: 0;
    font-size: 20px;
  }
  .sum {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 14px;
    font-weight: 600;
    color: var(--in);
  }
  .sum .bad {
    color: var(--warn);
  }
</style>
