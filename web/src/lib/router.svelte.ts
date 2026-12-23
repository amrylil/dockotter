export type ProjectSubpage = 'detail' | 'logs' | 'targets' | 'env' | 'settings';

export interface ProjectRouteMatch {
  id: string;
  subpage: ProjectSubpage;
}

class RouterState {
  pathname = $state(typeof window !== 'undefined' ? window.location.pathname : '/');
  search = $state(typeof window !== 'undefined' ? window.location.search : '');

  constructor() {
    if (typeof window !== 'undefined') {
      window.addEventListener('popstate', () => {
        this.pathname = window.location.pathname;
        this.search = window.location.search;
      });
    }
  }

  navigate(to: string, replace = false) {
    if (typeof window === 'undefined') return;
    const url = new URL(to, window.location.origin);
    if (replace) {
      window.history.replaceState({}, '', url.pathname + url.search);
    } else {
      window.history.pushState({}, '', url.pathname + url.search);
    }
    this.pathname = url.pathname;
    this.search = url.search;
  }

  setQuery(patch: Record<string, string | null | undefined>, replace = true) {
    if (typeof window === 'undefined') return;
    const params = new URLSearchParams(this.search);
    for (const [k, v] of Object.entries(patch)) {
      if (v === null || v === undefined || v === '') {
        params.delete(k);
      } else {
        params.set(k, v);
      }
    }
    const qs = params.toString();
    const target = this.pathname + (qs ? `?${qs}` : '');
    if (replace) {
      window.history.replaceState({}, '', target);
    } else {
      window.history.pushState({}, '', target);
    }
    this.search = qs ? `?${qs}` : '';
  }

  queryParam(key: string): string {
    return new URLSearchParams(this.search).get(key) ?? '';
  }

  matchProject(): ProjectRouteMatch | null {
    const clean = this.pathname.replace(/\/+$/, '');
    const m = /^\/projects\/([^/]+)(?:\/(logs|targets|env|settings))?$/.exec(clean);
    if (!m || m[1] === 'new') return null;
    const sub = (m[2] as ProjectSubpage | undefined) ?? 'detail';
    return { id: m[1], subpage: sub };
  }
}

export const router = new RouterState();
