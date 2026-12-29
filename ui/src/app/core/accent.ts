const STORAGE_KEY = 'reframe-accent';

const ACCENT_VARS = ['--primary', '--ring', '--sidebar-primary', '--sidebar-ring', '--chart-1'];
const FOREGROUND_VARS = ['--primary-foreground', '--sidebar-primary-foreground'];

export function isAccent(value: unknown): value is string {
  return typeof value === 'string' && /^#[0-9a-f]{6}$/i.test(value);
}

/** Black or white, whichever has the higher WCAG contrast against the colour. */
function readableOn(hex: string): string {
  const [r, g, b] = [1, 3, 5].map((start) => {
    const channel = parseInt(hex.slice(start, start + 2), 16) / 255;
    return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
  });
  const luminance = 0.2126 * r + 0.7152 * g + 0.0722 * b;
  return (luminance + 0.05) / 0.05 >= 1.05 / (luminance + 0.05) ? 'black' : 'white';
}

/** Overrides the stylesheet accent; an empty value restores it. */
export function applyAccent(accent: string): void {
  const style = document.documentElement.style;
  const valid = isAccent(accent);
  for (const name of ACCENT_VARS) {
    if (valid) style.setProperty(name, accent);
    else style.removeProperty(name);
  }
  for (const name of FOREGROUND_VARS) {
    if (valid) style.setProperty(name, readableOn(accent));
    else style.removeProperty(name);
  }
}

export function storedAccent(): string {
  const value = localStorage.getItem(STORAGE_KEY);
  return isAccent(value) ? value : '';
}

export function storeAccent(accent: string): void {
  if (isAccent(accent)) localStorage.setItem(STORAGE_KEY, accent);
  else localStorage.removeItem(STORAGE_KEY);
}
