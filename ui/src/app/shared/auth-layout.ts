import { Component, input } from '@angular/core';
import { Logo } from './logo';

@Component({
  selector: 'app-auth-layout',
  imports: [Logo],
  host: { class: 'bg-background grid min-h-svh lg:grid-cols-2' },
  template: `
    <div class="flex flex-col gap-4 p-6 md:p-10">
      <div class="flex items-center gap-2 font-medium">
        <app-logo class="size-7" />
        Reframe
      </div>
      <main class="flex flex-1 items-center justify-center">
        <div class="grid w-full max-w-sm gap-6">
          <div class="grid gap-1.5 text-center">
            <h1 class="text-2xl font-semibold tracking-tight">{{ title() }}</h1>
            @if (description()) {
              <p class="text-muted-foreground text-sm text-balance">{{ description() }}</p>
            }
          </div>
          <ng-content />
        </div>
      </main>
    </div>
    <aside class="bg-surface relative hidden items-center justify-center overflow-hidden border-s p-10 lg:flex" aria-hidden="true">
      <div class="grid w-full max-w-md gap-8">
        <div class="bg-card grid gap-4 rounded-xl border p-6">
          @for (row of rows; track row) {
            <div class="grid gap-2">
              <span class="bg-muted h-3 w-24 rounded-full"></span>
              <span class="bg-muted h-1.5 overflow-hidden rounded-full"><span class="bg-primary block h-full rounded-full" [style.width.%]="row"></span></span>
            </div>
          }
        </div>
        <div class="grid gap-2">
          <p class="text-xl font-semibold tracking-tight">Convert images, audio and video.</p>
          <p class="text-muted-foreground text-sm">Queue files by hand, or let watch folders do it for you.</p>
        </div>
      </div>
    </aside>
  `,
})
export class AuthLayout {
  readonly title = input.required<string>();
  readonly description = input('');
  readonly rows = [72, 45, 18];
}
