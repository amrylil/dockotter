import type { Deployment, DeploymentStep, DeploymentStepStatus } from './types';

const stepLabels: Record<string, string> = {
  git_sync: 'Git sync',
  git_checkout: 'Git checkout',
  registry_login: 'Registry login',
  load: 'Load image',
  restore_image: 'Restore image',
  env: 'Environment',
  build: 'Build',
  push: 'Push',
  pull: 'Pull',
  snapshot: 'Snapshot',
  migrate: 'Migrate',
  up: 'Start',
  verify: 'Verify',
};

export const stepStatusLabels: Record<DeploymentStepStatus, string> = {
  pending: 'Waiting',
  running: 'Running',
  success: 'Done',
  warning: 'Warning',
  failed: 'Failed',
  skipped: 'Skipped',
};

const toneStyles: Record<DeploymentStepStatus, string> = {
  pending: 'background-color: var(--status-idle-bg); color: var(--status-idle-fg);',
  running: 'background-color: var(--accent-tint); color: var(--accent);',
  success: 'background-color: var(--status-ok-bg); color: var(--status-ok-fg);',
  warning: 'background-color: var(--status-warn-bg); color: var(--status-warn-fg);',
  failed: 'background-color: var(--status-err-bg); color: var(--status-err-fg);',
  skipped: 'background-color: var(--status-idle-bg); color: var(--status-idle-fg);',
};

export function stepLabel(name: string): string {
  return stepLabels[name] ?? name;
}

export function stepToneStyle(status: DeploymentStepStatus): string {
  return toneStyles[status];
}

/** Steps that prepare what gets deployed. A deployment runs at most one, so the matrix shows them in one column. */
const sourceSteps = ['git_sync', 'git_checkout', 'restore_image', 'load'];

function columnOf(stepName: string): string {
  return sourceSteps.includes(stepName) ? 'source' : stepName;
}

export function columnLabel(column: string): string {
  if (column === 'source') return 'Source';
  if (column === 'registry_login') return 'Login';
  if (column === 'env') return 'Env';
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
