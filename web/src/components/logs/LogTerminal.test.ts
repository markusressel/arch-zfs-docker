import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import { foldableSections, makeMatcher, search, sectionStarts } from '../../utils/logView'
import LogTerminal from './LogTerminal.vue'

const lines = ['intro', '==> Build', 'checking gcc', 'error: it broke', '==> Publish', 'done', '==> Cleaning up...']

function render(collapsed = new Set<number>(), query = '') {
  const { ranges, hits } = search(lines, makeMatcher(query, { caseSensitive: false, regex: false }))
  const starts = sectionStarts(lines)
  return mount(LogTerminal, { props: { lines, starts, foldable: foldableSections(lines, starts), collapsed, ranges, current: hits[0] } })
}

it('highlights sections and errors and numbers the lines', () => {
  const w = render()
  const rows = w.findAll('.row')
  expect(rows).toHaveLength(7)
  expect(rows[1].classes()).toContain('section')
  expect(rows[3].classes()).toContain('error')
  expect(rows[3].find('.num').text()).toBe('4')
})

it('hides the lines of a collapsed section and asks to toggle it', async () => {
  const w = render(new Set([1]))
  expect(w.findAll('.row').map((r) => r.attributes('data-line'))).toEqual(['0', '1', '4', '5', '6'])
  await w.find('[data-line="1"] .fold').trigger('click')
  expect(w.emitted('toggle')).toEqual([[1]])
})

it('marks search hits and the current one', () => {
  const w = render(new Set(), 'e')
  const marks = w.findAll('mark.hit')
  expect(marks.length).toBeGreaterThan(1)
  expect(w.findAll('mark.current')).toHaveLength(1)
  expect(marks[0].classes()).toContain('current')
})

it('offers no toggle for a header without content', () => {
  const w = render()
  expect(w.find('[data-line="4"] button.fold').exists()).toBe(true)
  expect(w.find('[data-line="6"] button.fold').exists()).toBe(false)
})
