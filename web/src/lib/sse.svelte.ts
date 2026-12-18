import type { LogEvent } from './types';

export type SSEStatus = 'idle' | 'connecting' | 'open' | 'closed' | 'error';

export class SSEStream {
  status = $state<SSEStatus>('idle');
  private source: EventSource | null = null;
  private onEvent: (ev: LogEvent) => void;
  private onDone?: (payload: unknown) => void;

  constructor(options: { onEvent: (ev: LogEvent) => void; onDone?: (payload: unknown) => void }) {
    this.onEvent = options.onEvent;
    this.onDone = options.onDone;
  }

  connect(url: string | null, paused: boolean) {
    this.close();

    if (!url || paused) {
      this.status = paused ? 'closed' : 'idle';
      return;
    }

    this.status = 'connecting';
    const es = new EventSource(url, { withCredentials: true });
    this.source = es;
    let completed = false;

    es.onopen = () => {
      this.status = 'open';
    };

    es.addEventListener('log', (e: MessageEvent) => {
      try {
        const parsed = JSON.parse(e.data) as LogEvent;
        this.onEvent(parsed);
      } catch {
        this.onEvent({ message: String(e.data), is_error: false });
      }
    });

    es.addEventListener('done', (e: MessageEvent) => {
      completed = true;
      this.status = 'closed';
      try {
        this.onDone?.(e.data ? JSON.parse(e.data) : null);
      } catch {
        this.onDone?.(null);
      }
      es.close();
      if (this.source === es) {
        this.source = null;
      }
    });

    es.onerror = () => {
      if (completed) return;
      this.status = es.readyState === EventSource.CLOSED ? 'closed' : 'error';
    };
  }

  close() {
    if (this.source) {
      this.source.close();
      this.source = null;
    }
  }
}
