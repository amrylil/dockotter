export type ThemeMode = 'dark' | 'light';

const STORAGE_KEY = 'dockpilot_theme';

function readInitialTheme(): ThemeMode {
  if (typeof window === 'undefined') return 'dark';
  try {
    return window.localStorage.getItem(STORAGE_KEY) === 'light' ? 'light' : 'dark';
  } catch {
    return 'dark';
  }
}

class ThemeState {
  current = $state<ThemeMode>(readInitialTheme());

  get isDark(): boolean {
    return this.current === 'dark';
  }

  set(mode: ThemeMode) {
    this.current = mode;
    if (typeof document !== 'undefined') {
      document.documentElement.classList.toggle('dark', mode === 'dark');
    }
    if (typeof window !== 'undefined') {
      try {
        window.localStorage.setItem(STORAGE_KEY, mode);
      } catch {
        // Ignore storage write restrictions.
      }
    }
  }

  toggle() {
    this.set(this.current === 'dark' ? 'light' : 'dark');
  }
}

export const theme = new ThemeState();
