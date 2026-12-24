import { tr, type MessageKey } from './i18n.svelte';
import type { Deployment, DeploymentStep, DeploymentStepStatus } from './types';

const stepLabels: Record<string, MessageKey> = {
  git_sync: 'Git sync',
  git_checkout: 'Git checkout',
  registry_login: 'Registry login',
  load: 'Load image',
  restore_image: 'Restore image',
  compose: 'Compose file',
  env: 'Environment',
  build: 'Build',
  push: 'Push',
  pull: 'Pull',
  snapshot: 'Snapshot',
  migrate: 'Migrate',
  up: 'Start',
  verify: 'Verify',
};

const stepStatusLabels: Record<DeploymentStepStatus, MessageKey> = {
  pending: 'Waiting',
  running: 'Running',
  success: 'Done',
  warning: 'Warning',
  failed: 'Failed',
  skipped: 'Skipped',
};

const toneClasses: Record<DeploymentStepStatus, string> = {
  pending: 'bg-neutral-tertiary text-body',
  running: 'bg-brand-softer text-fg-brand-strong',
  success: 'bg-success-soft text-fg-success-strong',
  warning: 'bg-warning-soft text-fg-warning',
  failed: 'bg-danger-soft text-fg-danger-strong',
  skipped: 'bg-neutral-tertiary text-body',
};

export function stepLabel(name: string): string {
  const label = stepLabels[name];
  return label ? tr(label) : name;
}

export function stepStatusLabel(status: DeploymentStepStatus): string {
  return tr(stepStatusLabels[status]);
}

export function stepToneClass(status: DeploymentStepStatus): string {
  return toneClasses[status];
}

/** Steps that prepare what gets deployed. A deployment runs at most one, so the matrix shows them in one column. */
const sourceSteps = ['git_sync', 'git_checkout', 'restore_image', 'load'];

function columnOf(stepName: string): string {
  return sourceSteps.includes(stepName) ? 'source' : stepName;
}

export function columnLabel(column: string): string {
  if (column === 'source') return tr('Source');
  if (column === 'registry_login') return tr('Login');
  if (column === 'env') return tr('Env');
  return stepLabel(column);
}

export function stepInColumn(deployment: Deployment, column: string): DeploymentStep | undefined {
  return deployment.steps?.find((s) => columnOf(s.name) === column);
}

/**
 * Merges the steps of all deployments into one ordered column list.
 * A column missing from the list goes before the next column it shares with it, or else at the end,
 * so each deployment's order is kept.
 */
export function stepColumns(deployments: Deployment[]): string[] {
  const columns: string[] = [];
  // Builds come before what they ship, and migrations on request fit into the columns of deployments.
  const kinds = ['build', 'deploy', 'migrate'];
  // Oldest first, so a new deployment does not reorder existing columns.
  const ordered = [...deployments].sort((a, b) => kinds.indexOf(a.kind) - kinds.indexOf(b.kind) || a.id - b.id);
  for (const d of ordered) {
    const own = (d.steps ?? []).map((s) => columnOf(s.name));
    own.forEach((column, i) => {
      if (columns.includes(column)) return;
      const next = [...own.slice(i + 1), ...(d.kind === 'migrate' ? ['up'] : [])].find((c) => columns.includes(c));
      columns.splice(next ? columns.indexOf(next) : columns.length, 0, column);
    });
  }
  return columns;
}
