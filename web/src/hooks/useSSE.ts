import { useEffect, useRef, useState } from 'react';
import type { LogEvent } from '../lib/types';

export type SSEStatus = 'idle' | 'connecting' | 'open' | 'closed' | 'error';

interface UseSSEOptions {
  paused?: boolean;
  onEvent: (ev: LogEvent) => void;
  onDone?: (payload: unknown) => void;
}

export function useSSE(url: string | null, options: UseSSEOptions) {
  const { paused = false, onEvent, onDone } = options;
  const [status, setStatus] = useState<SSEStatus>(url ? 'connecting' : 'idle');
  const [nonce, setNonce] = useState(0);

  const onEventRef = useRef(onEvent);
  const onDoneRef = useRef(onDone);
  onEventRef.current = onEvent;
  onDoneRef.current = onDone;

  useEffect(() => {
    if (!url || paused) {
      setStatus(paused ? 'closed' : 'idle');
      return;
    }

    setStatus('connecting');
    const es = new EventSource(url, { withCredentials: true });
    let completed = false;

    es.onopen = () => {
      setStatus('open');
    };

    es.addEventListener('log', (e: MessageEvent) => {
      try {
        const parsed = JSON.parse(e.data) as LogEvent;
        onEventRef.current(parsed);
      } catch {
        onEventRef.current({ message: String(e.data), is_error: false });
      }
    });

    es.addEventListener('done', (e: MessageEvent) => {
      completed = true;
      setStatus('closed');
      try {
        onDoneRef.current?.(e.data ? JSON.parse(e.data) : null);
      } catch {
        onDoneRef.current?.(null);
      }
      es.close();
    });

    es.onerror = () => {
      if (completed) return;
      if (es.readyState === EventSource.CLOSED) {
        setStatus('closed');
      } else {
        setStatus('error');
      }
    };

    return () => {
      es.close();
    };
  }, [url, paused, nonce]);

  const reconnect = () => setNonce((n) => n + 1);

  return { status, reconnect };
}
