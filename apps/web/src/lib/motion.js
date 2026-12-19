import { slide } from 'svelte/transition'

// Svelte transitions shared across pages. Svelte runs them as CSS animations,
// and only when the element is added after its list or block first renders.
// read at call time, so a motion setting changed while the app is open applies without a reload
export const still = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches
const out = (t) => 1 - (1 - t) ** 4 // close to --ease-out

/** a list item joining: fade in, rising a few px; i staggers the first rows of a batch */
export function rise(node, i = 0) {
  return {
    delay: Math.min(Number(i) || 0, 8) * 24, // a bare in:rise passes no index
    duration: still() ? 120 : 260,
    easing: out,
    css: (t) => `opacity:${t}` + (still() ? '' : `;translate:0 ${(1 - t) * 8}px`),
  }
}

/** a number that changed: the new value slides up into place (dir -1 slides down) */
export function tick(node, dir = 1) {
  return {
    duration: still() ? 120 : 280,
    easing: out,
    css: (t) => `opacity:${t}` + (still() ? '' : `;translate:0 ${(1 - t) * 0.35 * dir}em`),
  }
}

/** a month label replaced from the arrow side that was pressed (dir -1 previous, 1 next) */
export function swap(node, dir = 1) {
  return {
    duration: still() ? 120 : 260,
    easing: out,
    css: (t) => `opacity:${t}` + (still() ? '' : `;translate:${(1 - t) * 16 * dir}px 0`),
  }
}

/** a chat bubble just sent or answered: grows from its tail corner (set transform-origin in CSS) */
export function pop(node, live) {
  if (!live) return { duration: 0 }
  return {
    duration: still() ? 150 : 300,
    easing: out,
    css: (t) => `opacity:${Math.min(1, t * 1.6)}` + (still() ? '' : `;scale:${0.9 + 0.1 * t};translate:0 ${(1 - t) * 10}px`),
  }
}

/** a live transaction landing: the row opens its own space, so the list below moves instead of jumping */
export function arrive(node, fresh) {
  if (!fresh) return { duration: 0 }
  if (still()) return { duration: 200, css: (t) => `opacity:${t}` }
  const h = node.offsetHeight
  return {
    duration: 420,
    easing: out,
    css: (t) => `opacity:${Math.min(1, t * 2)};height:${t * h}px;overflow:hidden`,
  }
}

/** closes a dialog.sheet after its exit transition; Svelte unmounts it on the close event */
export function shut(dialog) {
  if (!dialog?.open || dialog.classList.contains('closing')) return
  dialog.classList.add('closing')
  dialog.addEventListener('close', () => dialog.classList.remove('closing'), { once: true }) // Assets reuses its dialog
  setTimeout(() => dialog.close(), still() ? 0 : 200)
}

/** Esc closes a sheet natively at once; route it through the exit instead */
export const cancel = (e) => (e.preventDefault(), shut(e.currentTarget))

/** a field, message or panel that opens inside a form or card: it makes its own room (slide + fade) */
export function reveal(node) {
  if (still()) return { duration: 120, css: (t) => `opacity:${t}` }
  return slide(node, { duration: 200, easing: out })
}

/** a toast leaving: lifts back toward the top edge it dropped from, faster than it arrived */
export function lift(node) {
  return {
    duration: still() ? 120 : 180,
    easing: (t) => t * t * t,
    css: (t, u) => `opacity:${t}` + (still() ? '' : `;translate:0 ${-u * 12}px`),
  }
}

/** an icon button whose icon changes meaning (eye/eye-off, sun/moon): the new icon turns in */
export function turn(node) {
  return {
    duration: still() ? 120 : 240,
    easing: out,
    css: (t) => `opacity:${t}` + (still() ? '' : `;rotate:${(1 - t) * -90}deg;scale:${0.6 + 0.4 * t}`),
  }
}

/** runs a change that repaints the whole page (theme) as a crossfade where the browser can */
export function crossfade(change) {
  if (still() || !document.startViewTransition) return change()
  document.startViewTransition(change)
}
