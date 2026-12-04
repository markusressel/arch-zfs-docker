import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import { createAppRouter } from '../../router'
import type { VariantStatus } from '../../types/api'
import KernelStatusItem from './KernelStatusItem.vue'

const base: VariantStatus = {
  variant: 'lts',
  kernelPkg: 'linux-lts',
  upstreamKernel: '6.18.66-1',
  localKernel: '6.18.66.1',
  upToDate: true,
  checkedAt: '2026-12-04T10:00:00Z',
  moduleZfs: '2.4.5',
  utilsZfs: '2.4.5',
}

const render = (status: VariantStatus) => mount(KernelStatusItem, { props: { status, history: [] }, global: { plugins: [createAppRouter()] } })

it('shows the OpenZFS releases of the module and of zfs-utils', () => {
  const w = render(base)
  expect(w.text()).toContain('ZFS2.4.5')
  expect(w.text()).toContain('ZFS Tools2.4.5')
  expect(w.find('.mismatch').exists()).toBe(false)
})

it('flags a module built for an older OpenZFS than zfs-utils', () => {
  const w = render({ ...base, upToDate: false, moduleZfs: '2.4.4', zfsVersion: '2.4.5' })
  expect(w.findAll('.mismatch')).toHaveLength(2)
  expect(w.text()).toContain('ZFS rebuild needed')
})
