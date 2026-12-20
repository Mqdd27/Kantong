// In-browser stand-in for the Go API, used only by `vite build --mode demo` (GitHub Pages).
// Reads come from data.json (recorded by snapshot.mjs); transaction writes live in memory until reload.
import raw from './data.json?raw'

// Move every YYYY-MM so the snapshot's newest month is always "this month" (seeded days stop at 28).
const ym = (m) => { const [y, mo] = m.split('-').map(Number); return y * 12 + mo - 1 }
const now = new Date(Date.now() + 7 * 3600e3).toISOString().slice(0, 7)
const delta = ym(now) - ym(raw.match(/"base":"(\d{4}-\d{2})"/)[1])
const shifted = raw.replace(/\b(20\d\d)-(0[1-9]|1[0-2])\b/g, (_, y, m) => {
  const n = Number(y) * 12 + Number(m) - 1 + delta
  return `${Math.floor(n / 12)}-${String((n % 12) + 1).padStart(2, '0')}`
})
const { routes } = JSON.parse(shifted)
routes['/categories'].push({ name: 'Investasi', type: 'transfer' }) // built-in since 025, after the snapshot
routes['/categories'] = routes['/categories'].map((c, i) => ({ id: i + 1, custom: false, ...c })) // the snapshot predates ids and custom

const months = Object.keys(routes).filter((k) => k.startsWith('/transactions?month=')).sort()
const oldest = months[0].slice(-7)
let nextId = 1e6

const byNewest = (a, b) => (a.occurred_at < b.occurred_at ? 1 : -1)
const allTx = () => months.flatMap((k) => routes[k])
function listFor(m) {
  const k = `/transactions?month=${m}`
  if (!routes[k]) months.push(k), (routes[k] = [])
  return routes[k]
}
function find(id) {
  for (const k of months) {
    const i = routes[k].findIndex((t) => t.id === id)
    if (i >= 0) return [routes[k], i]
  }
  return [null, -1]
}
function put(t) {
  const list = listFor(t.occurred_at.slice(0, 7))
  list.push(t)
  list.sort(byNewest)
  return t
}

// Crypto postdates the snapshot: coin assets bought from BCA this month, valued at fixed demo prices.
const PRICES = { BTC: 1020000000, ETH: 38500000, SOL: 2400000, XRP: 36000, ADA: 9800, DOGE: 3300, BNB: 14500000 } // ponytail: IDR, not live
for (const [i, [name, cur, coins, cost]] of [['Pintu BTC', 'BTC', 0.00412, 4000000], ['Pintu ETH', 'ETH', 0.085, 3500000], ['Pintu SOL', 'SOL', 1.2, 3000000]].entries()) {
  const id = 9 + i, p = routes['/assets'], value = Math.round(coins * PRICES[cur])
  p.assets.push({ id, name, kind: 'crypto', currency: cur, balance: coins, invested: cost, note: '', target: null, target_date: null, return_pct: null,
    maturity: null, payout: 0, face: null, updated_at: `${now}-01T00:00:00Z`, rate: PRICES[cur], value_idr: value })
  p.total_idr += value
  p.invested_idr += cost
  const tx = put({ id: 900 + id, occurred_at: `${now}-0${i + 1}T20:15:00+07:00`, amount: cost, type: 'transfer', category: 'Investasi', merchant: 'Pintu',
    account: 'BCA', to_account: name, note: '', source: 'manual', source_ref: null, confidence: null, needs_review: false, currency: 'IDR', orig_amount: null,
    to_currency: cur, to_amount: coins })
  routes[`/assets/${id}/activity`] = { transactions: [tx], orders: [] }
}

const reply = 'Ini versi demo, jadi Hermes tidak benar-benar dihubungi. Di Kantong yang kamu jalankan sendiri, jawaban datang dari agent Hermes kamu dan datanya dibaca lewat skill finance-*.'
const chatSession = { id: 1, title: 'Makan bulan ini boros tidak?', updated_at: `${now}-10 20:15:00` }
const chatMessages = [
  { id: 1, role: 'user', text: 'Makan bulan ini boros tidak?', created_at: chatSession.updated_at },
  { id: 2, role: 'assistant', text: 'Masih aman. Makan bulan ini sekitar 40% dari budget Rp2.000.000, dan jatah per harinya masih cukup sampai akhir bulan. Yang paling sering: GoFood dan warteg.', model: '9router:cc/claude-sonnet-5-5', created_at: chatSession.updated_at },
]

// more history for the chat sidebar, dated back from today
const olderChats = () => ['Sisa budget transport', 'Langganan yang bisa dihemat', 'Rencana dana darurat', 'Total aset kripto', 'Belanja online bulan lalu', 'Tagihan listrik naik?'].map((title, i) => ({
  id: 20 + i, title, updated_at: new Date(Date.now() - [0.1, 1, 3, 6, 12, 40][i] * 864e5).toISOString(),
}))

export async function api(path, { method = 'GET', body } = {}) {
  await new Promise((r) => setTimeout(r, 120)) // feel like a network
  const [route, query = ''] = path.split('?')
  const id = Number(route.split('/')[2])

  if (route === '/transactions' && method === 'GET' && query.startsWith('q=')) {
    const q = decodeURIComponent(query.slice(2)).toLowerCase()
    return allTx().filter((t) => [t.merchant, t.note, t.category, t.account].some((v) => v.toLowerCase().includes(q))).sort(byNewest).slice(0, 200)
  }
  if (route === '/export') { // preview for the export sheet (same rules as the server); the demo has no file to download
    const p = new URLSearchParams(query)
    const q = (p.get('q') || '').trim().toLowerCase()
    const from = p.get('from') || ''
    const to = p.get('to') || ''
    const m = !q && !from && !to && p.get('month')
    const cats = [...new Set(p.getAll('category').filter(Boolean))]
    const accts = [...new Set(p.getAll('account').map((a) => a.trim().toLowerCase()).filter(Boolean))]
    const inAccts = (t) => [t.account, t.to_account].some((a) => accts.includes((a || '').trim().toLowerCase()))
    if (from && to && from > to) throw new Error('from is after to')
    const day = (t) => t.occurred_at.slice(0, 10)
    const list = allTx().filter((t) => (!q || [t.merchant, t.note, t.category, t.account].some((v) => v.toLowerCase().includes(q))) &&
      (!from || day(t) >= from) && (!to || day(t) <= to) && (!m || t.occurred_at.startsWith(m)) && (!cats.length || cats.includes(t.category)) && (!accts.length || inAccts(t))).sort(byNewest)
    const slug = (v) => v.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
    const names = cats.map(slug).join('+')
    const anames = accts.map(slug).join('+')
    const file = 'kantong' + (q ? '-cari-' + slug(q) : '') +
      (from || to ? `-${from || 'awal'}_${to || 'akhir'}` : m ? '-' + m : q ? '' : '-semua-' + new Date().toISOString().slice(0, 10)) +
      (!cats.length ? '' : cats.length <= 3 && names.length <= 40 ? '-' + names : `-${cats.length}-kategori`) +
      (!accts.length ? '' : accts.length <= 3 && anames.length <= 40 ? '-' + anames : `-${accts.length}-aset`) + '.xlsx'
    return { count: list.length, first: list.at(-1)?.occurred_at ?? '', last: list[0]?.occurred_at ?? '', in: list.reduce((n, t) => n + (t.type === 'in' ? t.amount : 0), 0), out: list.reduce((n, t) => n + (t.type === 'out' ? t.amount : 0), 0), file }
  }
  if (route === '/transactions' && method === 'POST') {
    const t = { id: nextId++, to_account: '', note: '', account: '', source: 'manual', source_ref: null, confidence: null, needs_review: false, currency: 'IDR', orig_amount: null, ...body }
    if (t.currency !== 'IDR' && !(t.amount > 0)) t.amount = Math.round(t.orig_amount * 16000) // ponytail: rough demo rate
    if (t.to_currency in PRICES && !(t.to_amount > 0)) t.to_amount = t.amount / PRICES[t.to_currency] // coins at the demo price
    return put(t)
  }
  if (route.startsWith('/transactions/')) {
    const [list, i] = find(id)
    if (!list) throw new Error('not found')
    const [old] = list.splice(i, 1)
    return method === 'DELETE' ? null : put({ ...old, ...body })
  }

  if (route === '/fx') {
    const c = new URLSearchParams(query).get('currency')
    if (c in PRICES) return { currency: c, idr: PRICES[c] }
    throw new Error(`demo: tidak ada harga ${c}`)
  }
  if (route === '/chat' && method === 'GET') return { enabled: true, sessions: [chatSession, ...olderChats()], models: ['9router:cc/claude-sonnet-5-5', '9router:cc/claude-opus-5-5', '9router:cc/claude-haiku-5-5'] }
  if (route === '/chat/1' && method === 'GET') return { messages: chatMessages }
  if (/^\/chat\/\d+$/.test(route) && method === 'GET') {
    const c = olderChats().find((x) => `/chat/${x.id}` === route)
    return { messages: c ? [{ id: 1, role: 'user', text: c.title, created_at: c.updated_at }, { id: 2, role: 'assistant', text: 'Contoh jawaban di demo.', model: '9router:cc/claude-sonnet-5-5', created_at: c.updated_at }] : [] }
  }
  if (route === '/chat' && method === 'POST') {
    const at = new Date().toISOString().replace('T', ' ').slice(0, 19)
    return { session: { id: 2, title: body.text.slice(0, 40), updated_at: at }, messages: [
      { id: Date.now(), role: 'user', text: body.text, created_at: at },
      { id: Date.now() + 1, role: 'assistant', text: reply, model: body.model, created_at: at },
    ] }
  }
  if (route === '/categories' && method === 'POST') {
    const list = routes['/categories']
    const name = body.name.trim()
    if (list.some((c) => c.type === body.type && c.name.toLowerCase() === name.toLowerCase())) throw new Error('category already exists')
    const c = { id: Math.max(0, ...list.map((x) => x.id ?? 0)) + 1, name, type: body.type, custom: true }
    list.push(c)
    return c
  }
  if (route.startsWith('/categories/') && method === 'PATCH') {
    const c = routes['/categories'].find((x) => x.id === id)
    if (!c) throw new Error('not found')
    if (!c.custom) throw new Error('built-in categories cannot be renamed')
    const name = body.name.trim()
    if (routes['/categories'].some((x) => x !== c && x.type === c.type && x.name.toLowerCase() === name.toLowerCase())) throw new Error('category already exists')
    c.name = name
    return c
  }
  if (route.startsWith('/categories/') && method === 'DELETE') {
    const list = routes['/categories']
    const c = list.find((x) => x.id === id)
    if (!c) throw new Error('not found')
    if (!c.custom) throw new Error('built-in categories cannot be deleted')
    list.splice(list.indexOf(c), 1)
    return { moved_to: 'Lainnya', transactions: 0, rules_deleted: 0 }
  }
  if (route === '/sessions' && method === 'GET') return [
    { id: 'a', user_agent: navigator.userAgent, ip: '100.64.0.2', created_at: `${now}-01T02:00:00Z`, last_seen: new Date().toISOString(), current: true },
    { id: 'b', user_agent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148', ip: '100.64.0.3', created_at: `${now}-02T01:00:00Z`, last_seen: `${now}-10T12:30:00Z`, current: false },
  ]
  if (route === '/shared' && method === 'GET') return []
  if (route === '/me') return { username: 'demo', telegram: { connected: true, chat_id: '123456789', from_env: true, own_bot: false, server_bot: true } }
  if (route === '/insight') return { month: body.month, months: body.months, text: reply }
  if (route === '/budget/suggest') return { month: body.month, overall: 6000000, categories: { Makan: 2000000, Transport: 600000, Jajan: 400000, Belanja: 800000, Tagihan: 1200000, Hiburan: 300000 },
    notes: ['Contoh usulan di demo: total Rp 6.000.000, sekitar 60% dari pemasukan rata-rata.', 'Tagihan disamakan dengan tagihan rutin bulan ini.', 'Jajan dan Belanja diturunkan sedikit dari rata-rata 3 bulan terakhir.'] }

  if (method !== 'GET') return null // other writes are accepted and forgotten
  if (path in routes) return routes[path]
  // months outside the snapshot: reuse the oldest (empty) month's shape
  const m = query.match(/month=(\d{4}-\d{2})/)?.[1]
  if (m) return JSON.parse(JSON.stringify(routes[`${route}?month=${oldest}`]).replaceAll(oldest, m))
  throw new Error(`demo: ${path} tidak tersedia`)
}
