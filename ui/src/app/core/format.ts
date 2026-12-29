export function bytes(value: number): string {
  const sign = value < 0 ? '-' : '';
  let n = Math.abs(value);
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let unit = 0;
  while (n >= 1024 && unit < units.length - 1) {
    n /= 1024;
    unit++;
  }
  return `${sign}${unit === 0 || n >= 10 ? Math.round(n) : n.toFixed(1)} ${units[unit]}`;
}

export function duration(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  if (s >= 3600) return `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`;
  if (s >= 60) return `${Math.floor(s / 60)}m ${s % 60}s`;
  return `${s}s`;
}

const dates = new Intl.DateTimeFormat('en-GB', { dateStyle: 'medium', timeStyle: 'short' });
export const when = (ms: number) => (ms ? dates.format(ms) : '');

export const baseName = (path: string) => path.split('/').filter(Boolean).pop() ?? path;

/** How much smaller, or larger, a finished job's output is. */
export function change(job: { status: string; originalSize: number; outputSize: number }): string {
  if (job.status !== 'success' || !job.originalSize) return '';
  const saved = job.originalSize - job.outputSize;
  return saved < 0 ? `${bytes(-saved)} larger` : `${bytes(saved)} saved`;
}
