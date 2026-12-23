// Shared class lists that follow the components of Flowbite v5.

type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'brand-soft' | 'danger-soft' | 'warning-soft' | 'success-soft';
type ButtonSize = 'xs' | 'sm' | 'base';
type Tone = 'success' | 'danger' | 'warning' | 'brand';

const buttonBase =
  'inline-flex items-center justify-center box-border border font-medium leading-5 rounded-base shadow-xs focus:ring-4 focus:outline-none disabled:opacity-50 disabled:cursor-not-allowed';

const buttonVariants: Record<ButtonVariant, string> = {
  primary: 'text-white bg-brand border-transparent hover:bg-brand-strong focus:ring-brand-medium',
  secondary:
    'text-body bg-neutral-secondary-medium border-default-medium hover:bg-neutral-tertiary-medium hover:text-heading focus:ring-neutral-tertiary',
  danger: 'text-white bg-danger border-transparent hover:bg-danger-strong focus:ring-danger-medium',
  'brand-soft': 'text-fg-brand-strong bg-brand-softer border-brand-subtle hover:bg-brand-soft focus:ring-brand-medium',
  'danger-soft':
    'text-fg-danger-strong bg-danger-soft border-danger-subtle hover:bg-danger-medium focus:ring-danger-medium',
  'warning-soft':
    'text-fg-warning bg-warning-soft border-warning-subtle hover:bg-warning-medium focus:ring-warning-medium',
  'success-soft':
    'text-fg-success-strong bg-success-soft border-success-subtle hover:bg-success-medium focus:ring-success-medium',
};

const buttonSizes: Record<ButtonSize, string> = {
  xs: 'text-xs px-2.5 py-1',
  sm: 'text-sm px-3 py-1.5',
  base: 'text-sm px-4 py-2',
};

export function btn(variant: ButtonVariant = 'secondary', size: ButtonSize = 'base'): string {
  return `${buttonBase} ${buttonVariants[variant]} ${buttonSizes[size]}`;
}

/** Borderless square button that holds only an icon. */
export const iconBtn =
  'inline-flex items-center justify-center text-body bg-transparent box-border border border-transparent hover:bg-neutral-tertiary hover:text-heading focus:ring-4 focus:ring-neutral-tertiary rounded-base p-2 focus:outline-none disabled:opacity-50 disabled:cursor-not-allowed';

const fieldBase =
  'bg-neutral-secondary-medium border border-default-medium text-heading text-sm rounded-base focus:ring-brand focus:border-brand shadow-xs placeholder:text-body disabled:opacity-60';

/** Text input or textarea. Add w-full unless it sits in a row. */
export const inputField = `${fieldBase} px-3 py-2`;
/** Leaves room for the arrow that the Flowbite plugin draws. */
export const selectField = `${fieldBase} ps-3 pe-9 py-2`;

export const card = 'bg-neutral-primary-soft border border-default rounded-base shadow-xs';

/** Label above a field, and the help text below it. */
export const fieldLabel = 'block mb-2 text-sm font-medium text-heading';
export const fieldHint = 'block mt-2 text-sm text-body';

const alertTones: Record<Tone, string> = {
  success: 'text-fg-success-strong bg-success-soft border-success-subtle',
  danger: 'text-fg-danger-strong bg-danger-soft border-danger-subtle',
  warning: 'text-fg-warning bg-warning-soft border-warning-subtle',
  brand: 'text-fg-brand-strong bg-brand-softer border-brand-subtle',
};

export function alert(tone: Tone): string {
  return `border rounded-base text-sm ${alertTones[tone]}`;
}

/** Tab in an underlined tab list. */
export function tab(active: boolean): string {
  return `-mb-px border-b-2 py-2.5 text-sm font-medium rounded-t-base focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand ${
    active ? 'border-brand text-fg-brand' : 'border-transparent text-body hover:text-fg-brand hover:border-default-strong'
  }`;
}

export const checkbox =
  'w-4 h-4 border border-default-medium rounded-xs bg-neutral-secondary-medium checked:bg-brand checked:border-brand focus:ring-2 focus:ring-brand-soft';
export const radio =
  'w-4 h-4 border border-default-medium rounded-full bg-neutral-secondary-medium checked:bg-brand checked:border-brand focus:ring-2 focus:ring-brand-soft';
