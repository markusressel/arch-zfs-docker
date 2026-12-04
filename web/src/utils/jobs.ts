import type { JobSummary } from '../types/api'

// Job lists are newest first, as served by the API.

export const isActive = (j: JobSummary) => j.status === 'Running' || j.status === 'Pending'
export const isFinished = (j: JobSummary) => j.status === 'Succeeded' || j.status === 'Failed'
/** Maintenance jobs (e.g. package removal) carry a task and never count as builds. */
export const isBuild = (j: JobSummary) => !j.task
export const isRemoval = (j: JobSummary) => j.task === 'remove-package'

const sameVariant = (a?: string, b?: string) => (a || '') === (b || '')
export const matchesVariant = (j: JobSummary, variant: string) => sameVariant(j.variant, variant)

/** Kernel variants the server builds for: "" is the standard kernel. */
export const KNOWN_VARIANTS = ['', 'lts']
export const variantLabel = (variant?: string) => (variant ? `linux-${variant}` : 'linux')

/** The kernel version a build built or tried to build: the one from its log, else the requested one. */
export const jobKernel = (j: JobSummary) => j.resolvedKernel || j.kernelVersion || ''
/** The OpenZFS version a build built or tried to build, "" when unknown. */
export const jobZfs = (j: JobSummary) => j.resolvedZfs || j.zfsVersion || ''

/**
 * What a build built or tried to build, e.g. "linux-lts 6.18.5-1, zfs 2.4.4": the versions from its log, which
 * says what "latest" meant at the time. Before the log names them, what was requested.
 */
export function buildTarget(j: JobSummary): string {
  return describe(j, jobKernel(j), jobZfs(j))
}

/** What a build was asked to build, e.g. "linux-lts latest". */
export function buildRequest(j: JobSummary): string {
  return describe(j, j.kernelVersion ?? '', j.zfsVersion ?? '')
}

function describe(j: JobSummary, kernelVersion: string, zfsVersion: string): string {
  const kernel = `${variantLabel(j.variant)} ${kernelVersion || 'latest'}`
  const target = zfsVersion ? `${kernel}, zfs ${zfsVersion}` : kernel
  return j.unsupportedKernel ? `${target}, unsupported kernel allowed` : target
}

export const countActiveBuilds = (jobs: JobSummary[]) => jobs.filter((j) => isBuild(j) && isActive(j)).length

/** The oldest active build of the kernel variant, i.e. the one that will publish first. */
export function activeBuild(jobs: JobSummary[], variant: string): JobSummary | undefined {
  return [...jobs].reverse().find((j) => isBuild(j) && isActive(j) && sameVariant(j.variant, variant))
}

/** The newest finished build of the variant, if it failed. */
export function lastFailedBuild(jobs: JobSummary[], variant: string): JobSummary | undefined {
  const last = jobs.find((j) => isBuild(j) && isFinished(j) && sameVariant(j.variant, variant))
  return last?.status === 'Failed' ? last : undefined
}

/** Builds page with the form prefilled to build the same target again. */
export function retryRoute(j: JobSummary) {
  const query: Record<string, string> = {}
  if (j.variant) query.variant = j.variant
  if (j.kernelVersion) query.kernel = j.kernelVersion
  if (j.zfsVersion) query.zfs = j.zfsVersion
  if (j.unsupportedKernel) query.unsupported = '1'
  return { name: 'builds', query }
}
