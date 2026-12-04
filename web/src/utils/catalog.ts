// The package catalog grouped the way a client installs it: per kernel package, one set per kernel version and OpenZFS
// release (the module, its headers and the zfs-utils of the same release), plus the kernel independent packages.

import type { PackageInfo, VariantStatus } from '../types/api'
import { dotted, packageVariant } from './packages'
import { KNOWN_VARIANTS, variantLabel } from './jobs'

/** Packages for one kernel version and OpenZFS release. */
export interface ModuleSet {
  key: string
  variant: string
  /** As in package file names: dots only, e.g. "7.3.6.arch1.2". */
  kernelVersion: string
  zfsVersion: string
  module?: PackageInfo
  headers?: PackageInfo
  /** zfs-utils of the same OpenZFS release; a client cannot install the module without it. */
  utils?: PackageInfo
  /** Newest file of the set. */
  builtAt: string
  /** Built for the kernel Arch Linux currently ships. */
  current: boolean
  /** Built for the newest OpenZFS release in the repository. */
  newestZfs: boolean
}

export interface KernelGroup {
  variant: string
  /** "linux", "linux-lts" */
  kernelPkg: string
  upstream?: VariantStatus
  /** Newest kernel first, then newest OpenZFS. */
  sets: ModuleSet[]
  /** The upstream kernel, when the repository has no module for it. */
  missingKernel?: string
}

export interface UtilsSet {
  version: string
  utils?: PackageInfo
  debug?: PackageInfo
  builtAt: string
  /** Module sets that need this release. */
  usedBy: number
}

export interface GroupedCatalog {
  kernels: KernelGroup[]
  /** Newest OpenZFS release first. */
  utils: UtilsSet[]
}

const byVersionDesc = (a: string, b: string) => b.localeCompare(a, undefined, { numeric: true })
const newest = (files: Array<PackageInfo | undefined>) =>
  files
    .filter((p): p is PackageInfo => !!p)
    .map((p) => p.modTime)
    .sort()
    .pop() ?? ''

export function groupCatalog(packages: PackageInfo[], upstream: VariantStatus[]): GroupedCatalog {
  const utilsByVersion = new Map<string, UtilsSet>()
  for (const p of packages) {
    if (p.packageName !== 'zfs-utils' && p.packageName !== 'zfs-utils-debug') continue
    const u = utilsByVersion.get(p.version) ?? { version: p.version, builtAt: '', usedBy: 0 }
    if (p.packageName === 'zfs-utils') u.utils = p
    else u.debug = p
    u.builtAt = newest([u.utils, u.debug])
    utilsByVersion.set(p.version, u)
  }
  const newestZfs = [...utilsByVersion.keys(), ...packages.filter((p) => p.kernelVersion).map((p) => p.version)].sort(byVersionDesc)[0]

  const sets = new Map<string, ModuleSet>()
  for (const p of packages) {
    const variant = packageVariant(p.packageName)
    if (variant === null || !p.kernelVersion) continue
    const kernelVersion = dotted(p.kernelVersion)
    const key = `${variant}|${kernelVersion}|${p.version}`
    const set = sets.get(key) ?? {
      key,
      variant,
      kernelVersion,
      zfsVersion: p.version,
      builtAt: '',
      current: false,
      newestZfs: p.version === newestZfs,
    }
    if (p.packageName.endsWith('-headers')) set.headers = p
    else set.module = p
    sets.set(key, set)
  }

  const variants = [...new Set([...KNOWN_VARIANTS, ...[...sets.values()].map((s) => s.variant)])]
  const kernels = variants.map((variant): KernelGroup => {
    const up = upstream.find((u) => (u.variant || '') === variant)
    const own = [...sets.values()]
      .filter((s) => s.variant === variant)
      .map((s) => {
        const utils = utilsByVersion.get(s.zfsVersion)
        if (utils) utils.usedBy++
        return {
          ...s,
          utils: utils?.utils,
          builtAt: newest([s.module, s.headers]),
          current: !!up && dotted(up.upstreamKernel) === s.kernelVersion,
        }
      })
      .sort((a, b) => byVersionDesc(a.kernelVersion, b.kernelVersion) || byVersionDesc(a.zfsVersion, b.zfsVersion))
    const built = own.some((s) => s.current && s.module)
    return {
      variant,
      kernelPkg: up?.kernelPkg ?? variantLabel(variant),
      upstream: up,
      sets: own,
      missingKernel: up && !built ? up.upstreamKernel : undefined,
    }
  })

  return { kernels, utils: [...utilsByVersion.values()].sort((a, b) => byVersionDesc(a.version, b.version)) }
}

/** The files of a set, for downloads and the search. */
export const setFiles = (s: ModuleSet): PackageInfo[] => [s.module, s.headers].filter((p): p is PackageInfo => !!p)
export const utilsFiles = (u: UtilsSet): PackageInfo[] => [u.utils, u.debug].filter((p): p is PackageInfo => !!p)
