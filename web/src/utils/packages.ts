import type { JobSummary, PackageInfo, VariantStatus } from '../types/api'
import { jobKernel, jobZfs } from './jobs'

export function filterPackages(packages: PackageInfo[], term: string): PackageInfo[] {
  const q = term.toLowerCase().trim()
  if (!q) return packages
  return packages.filter(
    (p) =>
      p.packageName.toLowerCase().includes(q) ||
      p.version.toLowerCase().includes(q) ||
      (p.kernelVersion ?? '').toLowerCase().includes(q),
  )
}

/** Kernel version as it appears in package file names (all separators are dots). */
export const dotted = (v: string) => v.trim().replace(/-/g, '.')

/** "lts" / "" for kernel module packages, null for kernel independent ones (zfs-utils). */
export function packageVariant(packageName: string): string | null {
  if (packageName === 'zfs-linux' || packageName === 'zfs-linux-headers') return ''
  if (packageName === 'zfs-linux-lts' || packageName === 'zfs-linux-lts-headers') return 'lts'
  return null
}

/**
 * Whether a build job produced (or at least explicitly targeted) the package.
 * Jobs that asked for "latest" match by the version from their log; without it they cannot be matched.
 */
export function jobBuiltPackage(job: JobSummary, pkg: PackageInfo): boolean {
  const kernel = jobKernel(job)
  const zfs = jobZfs(job)
  if (job.status !== 'Succeeded' || !kernel || !pkg.kernelVersion) return false
  if (packageVariant(pkg.packageName) !== (job.variant || '')) return false
  if (zfs && zfs !== pkg.version) return false
  return dotted(kernel) === dotted(pkg.kernelVersion)
}

/** Slack around a job's run time for the time stamp of a file it wrote. */
const FILE_TIME_SLACK_MS = 60_000

/**
 * Whether a build job produced a package that does not depend on the kernel (zfs-utils). A build makes it first,
 * when the repository does not have its OpenZFS version yet, so the job of the same version that ran while the file
 * was written made it.
 */
export function jobBuiltKernelIndependentPackage(job: JobSummary, pkg: PackageInfo): boolean {
  if (job.status !== 'Succeeded' || pkg.kernelVersion || jobZfs(job) !== pkg.version) return false
  if (!job.startTime || !job.endTime || !pkg.modTime) return false
  const written = new Date(pkg.modTime).getTime()
  return written >= new Date(job.startTime).getTime() - FILE_TIME_SLACK_MS && written <= new Date(job.endTime).getTime() + FILE_TIME_SLACK_MS
}

/** Newest succeeded job (list is newest first) that built the package. */
export function findBuildForPackage(pkg: PackageInfo, jobs: JobSummary[]): JobSummary | undefined {
  return jobs.find((j) => (pkg.kernelVersion ? jobBuiltPackage(j, pkg) : jobBuiltKernelIndependentPackage(j, pkg)))
}

/** Packages a job produced, used to link a build to the catalog. */
export function packagesForJob(job: JobSummary, packages: PackageInfo[]): PackageInfo[] {
  return packages.filter((p) => jobBuiltPackage(job, p))
}

export type RemovalImpact =
  /** Main package of the current upstream kernel: the sync rebuilds it right away. */
  | 'rebuild'
  /** Headers of the current upstream kernel: only rebuilt together with the main package. */
  | 'headers'
  /** Kernel independent package (zfs-utils): rebuilt by the next kernel build. */
  | 'utils'
  /** Build for another kernel: stays removed. */
  | 'older'

/** What happens on the next upstream sync after the package was removed. */
export function removalImpact(pkg: PackageInfo, upstream: VariantStatus[]): RemovalImpact {
  const variant = packageVariant(pkg.packageName)
  if (variant === null) return 'utils'
  const current = upstream.find((u) => (u.variant || '') === variant)
  const isCurrent = !!current && !!pkg.kernelVersion && dotted(current.upstreamKernel) === dotted(pkg.kernelVersion)
  if (!isCurrent) return 'older'
  return pkg.packageName.endsWith('-headers') ? 'headers' : 'rebuild'
}

/** The kernel module package (e.g. zfs-linux-lts) currently published for a kernel variant, newest first. */
export function publishedModule(packages: PackageInfo[], variant: string): PackageInfo | undefined {
  return packages
    .filter((p) => !p.packageName.endsWith('-headers') && packageVariant(p.packageName) === variant)
    .sort((a, b) => b.modTime.localeCompare(a.modTime))[0]
}
