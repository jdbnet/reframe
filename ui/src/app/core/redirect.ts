/** A path on this site, safe to send someone to after signing in. */
export function safeRedirect(path: string | null): string {
  return path && /^\/(?![/\\])/.test(path) ? path : '/';
}
