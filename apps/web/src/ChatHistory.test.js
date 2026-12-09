import { describe, expect, test, vi } from 'vitest'
import { render } from 'svelte/server'
import ChatHistory from './ChatHistory.svelte'

const today = new Date().toISOString()
const chats = (n) => Array.from({ length: n }, (_, i) => ({ id: n - i, title: `Chat ${n - i}`, updated_at: today }))
const html = (props) => render(ChatHistory, { props: { sessions: [], current: 0, busy: false, onchoose: vi.fn(), ...props } }).body

describe('ChatHistory', () => {
  test('lists chats under their group and marks the open one', () => {
    const body = html({ sessions: chats(3), current: 2 })
    expect(body).toMatch(/<h2[^>]*>Hari ini<\/h2>/)
    for (const t of ['Chat 1', 'Chat 2', 'Chat 3']) expect(body).toContain(t)
    expect(body.match(/aria-current="page"/g)).toHaveLength(1)
    expect(body).toMatch(/aria-current="page"[^>]*>Chat 2</)
  })

  test('empty history', () => expect(html({})).toContain('Belum ada chat.'))

  test('search shows only past 5 chats and filters the list', () => {
    expect(html({ sessions: chats(5) })).not.toContain('Cari chat')
    const body = html({ sessions: chats(6), find: 'Chat 6' })
    expect(body).toContain('Cari chat')
    expect(body).toContain('Chat 6')
    expect(body).not.toContain('Chat 5')
    expect(html({ sessions: chats(6), find: 'zzz' })).toContain('Tidak ada chat yang cocok.')
  })

  test('busy disables picking a chat', () => {
    const body = html({ sessions: chats(2), busy: true })
    expect(body.match(/<button[^>]*disabled/g)).toHaveLength(3) // Chat baru + 2 chats
  })
})
