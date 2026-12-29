import { Injectable, inject, signal } from '@angular/core';
import { applyAccent, storeAccent, storedAccent } from './accent';
import { Api } from './api';

const THEME_KEY = 'reframe-theme';

/** Light or dark is per browser; the accent colour is stored on the server and shared. */
@Injectable({ providedIn: 'root' })
export class Appearance {
  private readonly api = inject(Api);

  // index.html has already set the class before the app started.
  readonly dark = signal(document.documentElement.classList.contains('dark'));
  /** Empty when using the built-in colour. */
  readonly accent = signal(storedAccent());

  async load(): Promise<void> {
    try {
      this.commit((await this.api.appearance()).accent);
    } catch {
      // Keep the stored colour when the server cannot be reached.
    }
  }

  async saveAccent(accent: string): Promise<void> {
    this.commit((await this.api.saveAppearance({ accent })).accent);
  }

  setDark(value: boolean): void {
    this.dark.set(value);
    document.documentElement.classList.toggle('dark', value);
    localStorage.setItem(THEME_KEY, value ? 'dark' : 'light');
  }

  toggle(): void {
    this.setDark(!this.dark());
  }

  private commit(accent: string): void {
    this.accent.set(accent);
    storeAccent(accent);
    applyAccent(accent);
  }
}
