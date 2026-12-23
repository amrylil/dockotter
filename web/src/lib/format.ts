import { language, tr } from './i18n.svelte';
import type { EnvVarItem, PortBinding } from './types';

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  const val = bytes / Math.pow(1024, i);
  return `${val.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

export function formatUptime(seconds: number): string {
  if (!seconds || seconds < 0) return tr('{n}m', { n: 0 });
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const parts: string[] = [];
  if (d > 0) parts.push(tr('{n}d', { n: d }));
  if (h > 0) parts.push(tr('{n}h', { n: h }));
  parts.push(tr('{n}m', { n: m }));
  return parts.join(' ');
}

export function formatDateTime(iso?: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(language.locale, {
    year: 'numeric',
    month: 'short',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

export function formatDuration(startIso?: string, endIso?: string): string {
  if (!startIso) return '-';
  const start = new Date(startIso).getTime();
  const end = endIso ? new Date(endIso).getTime() : Date.now();
  if (Number.isNaN(start) || Number.isNaN(end) || end < start) return '-';
  const sec = Math.round((end - start) / 1000);
  if (sec < 60) return tr('{n}s', { n: sec });
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${tr('{n}m', { n: m })} ${tr('{n}s', { n: s })}`;
}

/** An image without a name is listed by its full ID, which is shortened here as Docker does. */
export function formatImage(image: string): string {
  return image.startsWith('sha256:') ? image.slice(7, 19) : image;
}

/** Docker lists a published port once for IPv4 and once for IPv6; it is shown once here. */
export function formatPorts(ports?: PortBinding[]): string[] {
  const list = (ports ?? []).map((p) =>
    p.public_port ? `${p.public_port}->${p.private_port}/${p.type}` : `${p.private_port}/${p.type}`,
  );
  return list.length ? [...new Set(list)] : ['-'];
}

export function slugify(name: string): string {
  return name
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 63);
}

export function parseDotEnvText(raw: string, existingSecrets?: Map<string, boolean>): EnvVarItem[] {
  const result: EnvVarItem[] = [];
  const seen = new Map<string, number>();

  for (const rawLine of raw.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line || line.startsWith('#')) continue;

    const cleaned = line.startsWith('export ') ? line.slice(7).trim() : line;
    const eqIdx = cleaned.indexOf('=');
    if (eqIdx <= 0) continue;

    const key = cleaned.slice(0, eqIdx).trim();
    let val = cleaned.slice(eqIdx + 1).trim();

    if (
      (val.startsWith('"') && val.endsWith('"') && val.length >= 2) ||
      (val.startsWith("'") && val.endsWith("'") && val.length >= 2)
    ) {
      const quote = val[0];
      val = val.slice(1, -1);
      if (quote === '"') {
        val = val
          .replace(/\\n/g, '\n')
          .replace(/\\r/g, '\r')
          .replace(/\\"/g, '"')
          .replace(/\\\$/g, '$')
          .replace(/\\\\/g, '\\');
      }
    }

    const isSecret = existingSecrets?.get(key) ?? /secret|pass|token|key|pwd/i.test(key);
    const item: EnvVarItem = { key, value: val, is_secret: isSecret };

    if (seen.has(key)) {
      result[seen.get(key)!] = item;
    } else {
      seen.set(key, result.length);
      result.push(item);
    }
  }
  return result;
}

export function toDotEnvText(vars: EnvVarItem[]): string {
  return vars
    .map((v) => {
      if (v.value === '') return `${v.key}=""`;
      if (/[\s"'#$\\=\n\r]/.test(v.value)) {
        const escaped = v.value
          .replace(/\\/g, '\\\\')
          .replace(/"/g, '\\"')
          .replace(/\n/g, '\\n')
          .replace(/\r/g, '\\r')
          .replace(/\$/g, '\\$');
        return `${v.key}="${escaped}"`;
      }
      return `${v.key}=${v.value}`;
    })
    .join('\n');
}
