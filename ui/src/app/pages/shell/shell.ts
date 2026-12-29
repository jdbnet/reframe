import { CdkScrollable } from '@angular/cdk/scrolling';
import { Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, NavigationStart, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideChevronsUpDown, lucideCornerDownLeft, lucideLogOut, lucideMoon, lucideSearch, lucideSettings, lucideSun } from '@ng-icons/lucide';
import { HlmBreadcrumbImports } from '@spartan-ng/helm/breadcrumb';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmCommandImports } from '@spartan-ng/helm/command';
import { HlmDropdownMenuImports } from '@spartan-ng/helm/dropdown-menu';
import { HlmKbdImports } from '@spartan-ng/helm/kbd';
import { HlmScrollAreaImports } from '@spartan-ng/helm/scroll-area';
import { HlmSeparatorImports } from '@spartan-ng/helm/separator';
import { HlmSidebarImports } from '@spartan-ng/helm/sidebar';
import { NgScrollbarModule } from 'ngx-scrollbar';
import { filter } from 'rxjs';
import { Appearance } from '../../core/appearance';
import { NAV, NAV_ICONS } from '../../core/nav';
import { PageTitle } from '../../core/page';
import { Session } from '../../core/session';
import { showProgressInTab } from '../../core/tab-progress';
import { Logo } from '../../shared/logo';

@Component({
  selector: 'app-shell',
  imports: [
    RouterOutlet,
    RouterLink,
    RouterLinkActive,
    Logo,
    NgIcon,
    NgScrollbarModule,
    CdkScrollable,
    HlmBreadcrumbImports,
    HlmButtonImports,
    HlmCommandImports,
    HlmDropdownMenuImports,
    HlmKbdImports,
    HlmScrollAreaImports,
    HlmSeparatorImports,
    HlmSidebarImports,
  ],
  providers: [
    provideIcons({ ...NAV_ICONS, lucideChevronsUpDown, lucideCornerDownLeft, lucideLogOut, lucideMoon, lucideSearch, lucideSettings, lucideSun }),
  ],
  host: { '(document:keydown)': 'onKeydown($event)' },
  templateUrl: './shell.html',
})
export class Shell {
  readonly session = inject(Session);
  readonly appearance = inject(Appearance);
  readonly page = inject(PageTitle);
  private readonly router = inject(Router);

  readonly url = signal(this.router.url);
  readonly searchOpen = signal(false);
  readonly isMac = /Mac|iPhone|iPad/.test(navigator.platform);
  readonly filter = (value: string, search: string) => value.toLowerCase().includes(search.trim().toLowerCase());
  readonly groups = [...new Set(NAV.map((item) => item.group))].map((label) => ({ label, items: NAV.filter((item) => item.group === label) }));
  readonly section = computed(() => {
    const path = this.url().split('?')[0];
    const match = [...NAV].reverse().find((item) => path === item.to || (!item.exact && path.startsWith(`${item.to}/`)));
    return match ?? NAV[0];
  });
  readonly who = computed(() => (this.session.authRequired() ? this.session.username() : 'Local'));
  readonly initials = computed(() => this.who().slice(0, 2).toUpperCase());

  constructor() {
    showProgressInTab();
    this.router.events
      .pipe(
        filter((event): event is NavigationStart | NavigationEnd => event instanceof NavigationStart || event instanceof NavigationEnd),
        takeUntilDestroyed(),
      )
      .subscribe((event) => {
        if (event instanceof NavigationStart) this.page.detail.set('');
        else this.url.set(event.urlAfterRedirects);
      });
  }

  openSearch(): void {
    this.searchOpen.set(true);
  }

  onSearchState(state: 'open' | 'closed'): void {
    this.searchOpen.set(state === 'open');
  }

  async go(commands: unknown[]): Promise<void> {
    this.searchOpen.set(false);
    await this.router.navigate(commands);
  }

  async logout(): Promise<void> {
    this.searchOpen.set(false);
    await this.session.logout();
  }

  onKeydown(event: KeyboardEvent): void {
    const target = event.target as HTMLElement | null;
    const typing = target?.tagName === 'INPUT' || target?.tagName === 'TEXTAREA' || target?.isContentEditable;
    const modK = (event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k';
    if (modK || (event.key === '/' && !typing)) {
      event.preventDefault();
      this.searchOpen.set(!this.searchOpen());
    }
  }
}
