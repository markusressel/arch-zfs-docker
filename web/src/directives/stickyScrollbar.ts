import type { Directive } from 'vue'

// A wide table scrolls horizontally inside its card, but its scrollbar sits below the last row. On a long table that
// is off screen, so a mouse user had to scroll the page to the end to reach it. This directive (on a v-table) adds a
// copy of the scrollbar that sticks to the bottom of the window while the table's own bar is out of view, and keeps
// both in step. The page itself stays the only vertical scroll.

interface State {
  dispose: () => void
}

const states = new WeakMap<HTMLElement, State>()

export const vStickyScrollbar: Directive<HTMLElement> = {
  mounted(el) {
    const wrapper = el.querySelector<HTMLElement>('.v-table__wrapper') ?? el
    const bar = document.createElement('div')
    bar.className = 'sticky-scrollbar'
    bar.setAttribute('aria-hidden', 'true')
    bar.hidden = true
    const inner = document.createElement('div')
    bar.appendChild(inner)
    wrapper.after(bar)

    const update = () => {
      inner.style.width = `${wrapper.scrollWidth}px`
      const rect = wrapper.getBoundingClientRect()
      const overflows = wrapper.scrollWidth > wrapper.clientWidth + 1
      // Only while the table is on screen but its bottom edge, with the native bar, is below the window.
      const nativeOffScreen = rect.top < window.innerHeight && rect.bottom > window.innerHeight
      bar.hidden = !(overflows && nativeOffScreen)
      if (!bar.hidden && bar.scrollLeft !== wrapper.scrollLeft) bar.scrollLeft = wrapper.scrollLeft
    }
    const fromBar = () => {
      if (wrapper.scrollLeft !== bar.scrollLeft) wrapper.scrollLeft = bar.scrollLeft
    }
    const fromWrapper = () => {
      if (!bar.hidden && bar.scrollLeft !== wrapper.scrollLeft) bar.scrollLeft = wrapper.scrollLeft
    }

    bar.addEventListener('scroll', fromBar, { passive: true })
    wrapper.addEventListener('scroll', fromWrapper, { passive: true })
    window.addEventListener('scroll', update, { passive: true })
    window.addEventListener('resize', update)
    const resize = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(update)
    resize?.observe(wrapper)
    const table = wrapper.querySelector('table')
    if (table) resize?.observe(table)
    update()

    states.set(el, {
      dispose: () => {
        bar.removeEventListener('scroll', fromBar)
        wrapper.removeEventListener('scroll', fromWrapper)
        window.removeEventListener('scroll', update)
        window.removeEventListener('resize', update)
        resize?.disconnect()
        bar.remove()
      },
    })
  },
  unmounted(el) {
    states.get(el)?.dispose()
    states.delete(el)
  },
}
