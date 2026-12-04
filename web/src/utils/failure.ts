import { mdiCloudAlert, mdiHammerWrench, mdiLinux } from '@mdi/js'
import type { BuildFailure } from '../types/api'

export interface FailureCategory {
  label: string
  icon: string
  /** Color of the icon: a passing problem is a warning, one that needs a change is an error. */
  color: 'warning' | 'error'
}

/** How the UI shows the classified cause of a failed build. */
export const FAILURE_CATEGORIES: Record<BuildFailure['category'], FailureCategory> = {
  environment: { label: 'Environment', icon: mdiCloudAlert, color: 'warning' },
  kernel: { label: 'Kernel', icon: mdiLinux, color: 'error' },
  build: { label: 'Build', icon: mdiHammerWrench, color: 'error' },
}

export const failureCategory = (f: BuildFailure): FailureCategory =>
  FAILURE_CATEGORIES[f.category] ?? { label: f.category, icon: mdiHammerWrench, color: 'error' }
