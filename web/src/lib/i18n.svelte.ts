import { dockerStatusWords, id, serverMessages } from './locales/id';

export type Language = 'en' | 'id';
/** The English text is the key. A text without an Indonesian translation is a type error. */
export type MessageKey = keyof typeof id;

const STORAGE_KEY = 'dockpilot_language';

function readInitialLanguage(): Language {
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY);
    if (saved === 'en' || saved === 'id') return saved;
  } catch {
    // Fall back to the browser language when storage is blocked.
  }
  return navigator.language.toLowerCase().startsWith('id') ? 'id' : 'en';
}

class LanguageState {
  current = $state<Language>(readInitialLanguage());

  constructor() {
    document.documentElement.lang = this.current;
  }

  /** For dates and numbers. */
  get locale(): string {
    return this.current === 'id' ? 'id-ID' : 'en-US';
  }

  set(language: Language) {
    this.current = language;
    document.documentElement.lang = language;
    try {
      window.localStorage.setItem(STORAGE_KEY, language);
    } catch {
      // Ignore storage write restrictions.
    }
  }
}

export const language = new LanguageState();

/** Translates a UI text and fills in its {placeholders}. Call it where the text is shown, so it follows the language. */
export function tr(key: MessageKey, params: Record<string, string | number> = {}): string {
  const text: string = language.current === 'id' ? id[key] : key;
  return text.replace(/\{(\w+)\}/g, (match, name: string) => String(params[name] ?? match));
}

/** Translates an error message of the API, or returns it as it is. */
export function trServer(message: string): string {
  return language.current === 'id' ? (serverMessages[message] ?? message) : message;
}

/** Translates the status text that Docker reports for a running container. */
export function trDockerStatus(status: string): string {
  if (language.current !== 'id') return status;
  return dockerStatusWords.reduce((text, [pattern, word]) => text.replace(pattern, word), status);
}
