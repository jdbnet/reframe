import { Injectable, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Api } from './api';

@Injectable({ providedIn: 'root' })
export class Session {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  private loading: Promise<void> | null = null;
  private loaded = false;

  readonly authRequired = signal(true);
  readonly authenticated = signal(false);
  readonly username = signal('');
  readonly version = signal('');
  readonly desktop = signal(false);

  ensure(): Promise<void> {
    if (this.loaded) return Promise.resolve();
    this.loading ??= this.refresh().finally(() => (this.loading = null));
    return this.loading;
  }

  async login(username: string, password: string): Promise<void> {
    await this.api.login(username, password);
    await this.refresh();
  }

  async logout(): Promise<void> {
    await this.api.logout();
    this.authenticated.set(false);
    await this.router.navigate(['/login']);
  }

  /** The server rejected the session: go to the login page and come back afterwards. */
  expire(): void {
    this.authenticated.set(false);
    const path = this.router.url;
    if (!path.startsWith('/login')) void this.router.navigate(['/login'], { queryParams: { redirect: path } });
  }

  private async refresh(): Promise<void> {
    const status = await this.api.authStatus();
    this.authRequired.set(status.authRequired);
    this.authenticated.set(status.authenticated);
    this.username.set(status.username);
    this.version.set(status.version ?? '');
    this.desktop.set(status.desktop);
    this.loaded = true;
  }
}
