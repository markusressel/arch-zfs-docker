import { describe, expect, it } from 'vitest'
import type { PackageInfo, VariantStatus } from '../types/api'
import { groupCatalog } from './catalog'

const pkg = (packageName: string, version: string, kernelVersion?: string, modTime = '2026-12-01T00:00:00Z'): PackageInfo => ({
  filename: `${packageName}-${version}-${kernelVersion}.pkg.tar.zst`,
  packageName,
  version,
  kernelVersion,
  arch: 'x86_64',
  sizeBytes: 1,
  sizeHuman: '1 B',
  modTime,
  downloadUrl: '/x',
})
const up = (variant: string, upstreamKernel: string): VariantStatus => ({
  variant,
  kernelPkg: variant ? `linux-${variant}` : 'linux',
  upstreamKernel,
  localKernel: '',
  upToDate: true,
  checkedAt: '',
})

describe('groupCatalog', () => {
  const packages = [
    pkg('zfs-linux', '2.4.5', '7.3.6.arch1.2', '2026-12-04T00:00:00Z'),
    pkg('zfs-linux-headers', '2.4.5', '7.3.6.arch1.2', '2026-12-04T00:00:01Z'),
    pkg('zfs-linux', '2.4.4', '7.3.6.arch1.2'),
    pkg('zfs-linux', '2.4.4', '7.2.14.arch1.1'),
    pkg('zfs-linux-headers', '2.4.4', '7.2.14.arch1.1'),
    pkg('zfs-linux-lts', '2.4.4', '6.18.9.1'),
    pkg('zfs-linux-lts', '2.4.4', '6.18.10.1'),
    pkg('zfs-utils', '2.4.5'),
    pkg('zfs-utils-debug', '2.4.5'),
  ]
  const g = groupCatalog(packages, [up('', '7.3.6.arch1-2'), up('lts', '6.18.11-1')])

  it('groups module and headers per kernel and OpenZFS release, newest first', () => {
    const linux = g.kernels.find((k) => k.variant === '')!
    expect(linux.sets.map((s) => `${s.kernelVersion} ${s.zfsVersion}`)).toEqual(['7.3.6.arch1.2 2.4.5', '7.3.6.arch1.2 2.4.4', '7.2.14.arch1.1 2.4.4'])
    const [first, second, third] = linux.sets
    expect(first).toMatchObject({ current: true, newestZfs: true, builtAt: '2026-12-04T00:00:01Z' })
    expect(first.module && first.headers && first.utils).toBeTruthy()
    expect(second.headers).toBeUndefined()
    expect(third).toMatchObject({ current: false, newestZfs: false })
    expect(third.utils).toBeUndefined() // zfs-utils 2.4.4 is gone: not installable
    expect(linux.missingKernel).toBeUndefined()
  })

  it('sorts kernel versions numerically and names an upstream kernel without a module', () => {
    const lts = g.kernels.find((k) => k.variant === 'lts')!
    expect(lts.sets.map((s) => s.kernelVersion)).toEqual(['6.18.10.1', '6.18.9.1'])
    expect(lts.missingKernel).toBe('6.18.11-1')
  })

  it('counts the module sets that need each zfs-utils release', () => {
    expect(g.utils).toHaveLength(1)
    expect(g.utils[0]).toMatchObject({ version: '2.4.5', usedBy: 1 })
    expect(g.utils[0].debug).toBeTruthy()
  })
})
