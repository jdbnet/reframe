import { Component } from '@angular/core';
import { AppearanceCard } from './appearance';
import { EngineCard } from './engine';
import { KeysCard } from './keys';
import { NotificationsCard } from './notifications';

@Component({
  selector: 'app-settings',
  imports: [AppearanceCard, EngineCard, KeysCard, NotificationsCard],
  host: { class: 'mx-auto w-full max-w-5xl' },
  // The grid is inside the host, as the shell lays every page out as a column.
  template: `
    <div class="grid grid-cols-1 items-start gap-4 @4xl/main:grid-cols-2">
      <div class="flex min-w-0 flex-col gap-4"><app-engine-card /><app-appearance-card /></div>
      <div class="flex min-w-0 flex-col gap-4"><app-keys-card /><app-notifications-card /></div>
    </div>
  `,
})
export class Settings {}
