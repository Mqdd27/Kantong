import { afterEach, describe, expect, test, vi } from 'vitest'
import { rise, still } from './motion.js'

// a matchMedia whose answer can be flipped, like changing the OS motion setting with the app open
let reduce = false
const stub = () => vi.stubGlobal('matchMedia', (q) => ({ matches: q.includes('reduce') && reduce }))

afterEach(() => {
  vi.unstubAllGlobals()
  reduce = false
})

describe('still', () => {
  test('false without matchMedia', () => expect(still()).toBe(false))

  test('follows the setting without a reload', () => {
    stub()
    expect(still()).toBe(false)
    reduce = true
    expect(still()).toBe(true)
    reduce = false
    expect(still()).toBe(false)
  })
})

describe('transitions read the setting when they run', () => {
  test('rise drops the movement once reduced motion is on', () => {
    stub()
    expect(rise(null).duration).toBe(260)
    expect(rise(null).css(0.5)).toContain('translate')
    reduce = true
    expect(rise(null).duration).toBe(120)
    expect(rise(null).css(0.5)).toBe('opacity:0.5')
  })
})
