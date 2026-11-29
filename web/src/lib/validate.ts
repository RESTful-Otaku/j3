// Client-side mirror of backend internal/validate. Never trust this alone;
// the server re-validates everything. Keeps UX consistent.
export const MaxNameLen = 200;
export const MaxEmailLen = 320;

export function cleanString(s: string, max = 5000): string {
  return (s ?? '').replace(/[-\u0000-\u001F\u007F]/g, '').trim().slice(0, max).trim();
}
export function cleanName(s: string): string { return cleanString(s, MaxNameLen); }
export function cleanEmail(s: string): string { return cleanString(s, MaxEmailLen).toLowerCase(); }
export function validEmail(s: string): boolean {
  const v = cleanEmail(s);
  if (!v || v.length > MaxEmailLen || v.includes('..')) return false;
  const at = v.lastIndexOf('@');
  if (at <= 0 || at === v.length - 1) return false;
  const domain = v.slice(at + 1);
  return domain.includes('.') && !/\s/.test(v);
}
export function clampInt(v: number, min: number, max: number): number {
  if (!Number.isFinite(v)) return min;
  return Math.min(max, Math.max(min, Math.trunc(v)));
}
export function clampFloat(v: number, min: number, max: number): number {
  if (Number.isNaN(v)) return min;
  if (!Number.isFinite(v)) return v > 0 ? max : min;
  return Math.min(max, Math.max(min, v));
}
