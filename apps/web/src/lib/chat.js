// Chat logic kept out of the components so it can be tested without a DOM.

const DAY = 864e5

/** Chats whose title matches find, grouped by age: [{ label, items }]. sessions come newest first. */
export function groupChats(sessions, find = '', now = new Date()) {
  const q = find.trim().toLowerCase()
  const today = new Date(now).setHours(0, 0, 0, 0)
  const label = (at) => {
    const d = (today - new Date(at)) / DAY
    return d <= 0 ? 'Hari ini' : d <= 1 ? 'Kemarin' : d <= 7 ? '7 hari terakhir' : d <= 30 ? '30 hari terakhir' : 'Lebih lama'
  }
  const out = []
  for (const c of sessions) {
    if (!c.title.toLowerCase().includes(q)) continue
    const l = label(c.updated_at)
    // join an existing group: a session moved to the top can leave the rest out of date order
    let g = out.find((x) => x.label === l)
    if (!g) out.push((g = { label: l, items: [] }))
    g.items.push(c)
  }
  return out
}

/** Chat to open on load: the last one used if it still exists, else the newest, else 0 (new chat). */
export const startSession = (sessions, last) => (sessions.some((c) => c.id === last) ? last : (sessions[0]?.id ?? 0))

/** Page title for the open chat. */
export const chatTitle = (sessions, current) => sessions.find((c) => c.id === current)?.title ?? 'Asisten'

/** "9router:cc/claude-haiku-4-5" -> "claude-haiku-4-5" */
export const raw = (m) => m.slice(m.indexOf(':') + 1).replace(/^.*\//, '')

/** "9router:cc/claude-haiku-4-5-20251001" -> "Haiku 4.5"; anything else keeps its own name */
export function short(m) {
  const name = raw(m).replace(/^claude-/, '').replace(/-\d{8}$/, '')
  const [word, ...ver] = name.split('-')
  return ver.length && ver.every((v) => /^\d+$/.test(v)) ? word[0].toUpperCase() + word.slice(1) + ' ' + ver.join('.') : name
}
