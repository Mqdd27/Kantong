import { describe, expect, test } from 'vitest'
import { chatTitle, groupChats, raw, short, startSession } from './chat.js'

const now = new Date(2026, 11, 9, 15) // 9 Dec 2026, 15:00 local
const at = (daysAgo) => new Date(2026, 11, 9 - daysAgo, 10).toISOString()
const sessions = [
  { id: 5, title: 'Budget makan', updated_at: at(0) },
  { id: 4, title: 'Aset emas', updated_at: at(0) },
  { id: 3, title: 'Boros di mana', updated_at: at(1) },
  { id: 2, title: 'Gaji masuk', updated_at: at(5) },
  { id: 1, title: 'Budget liburan', updated_at: at(90) },
]

describe('groupChats', () => {
  test('groups by age, newest first', () =>
    expect(groupChats(sessions, '', now).map((g) => [g.label, g.items.map((c) => c.id)])).toEqual([
      ['Hari ini', [5, 4]],
      ['Kemarin', [3]],
      ['7 hari terakhir', [2]],
      ['Lebih lama', [1]],
    ]))
  test('search ignores case and spaces', () =>
    expect(groupChats(sessions, '  BUDGET ', now).flatMap((g) => g.items.map((c) => c.id))).toEqual([5, 1]))
  test('no match gives no groups', () => expect(groupChats(sessions, 'zzz', now)).toEqual([]))
  test('empty history', () => expect(groupChats([], '', now)).toEqual([]))
  test('out of order: one group per label, newest group first', () =>
    expect(groupChats([sessions[2], sessions[0], sessions[4], sessions[1]], '', now).map((g) => [g.label, g.items.map((c) => c.id)])).toEqual([
      ['Hari ini', [5, 4]],
      ['Kemarin', [3]],
      ['Lebih lama', [1]],
    ]))
})

describe('startSession', () => {
  test('reopens the last chat', () => expect(startSession(sessions, 3)).toBe(3))
  test('last chat deleted: newest', () => expect(startSession(sessions, 99)).toBe(5))
  test('no chats: new chat', () => expect(startSession([], 3)).toBe(0))
})

describe('chatTitle', () => {
  test('open chat', () => expect(chatTitle(sessions, 4)).toBe('Aset emas'))
  test('new chat', () => expect(chatTitle(sessions, 0)).toBe('Asisten'))
})

describe('model names', () => {
  test.each([
    ['9router:cc/claude-haiku-4-5-20251001', 'Haiku 4.5', 'claude-haiku-4-5-20251001'],
    ['anthropic/claude-opus-5-5', 'Opus 5.5', 'claude-opus-5-5'],
    ['openai:gpt-5-mini', 'gpt-5-mini', 'gpt-5-mini'],
    ['llama3', 'llama3', 'llama3'],
  ])('%s', (m, s, r) => {
    expect(short(m)).toBe(s)
    expect(raw(m)).toBe(r)
  })
})
