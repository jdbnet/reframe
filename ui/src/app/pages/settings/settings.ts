import { Component } from '@angular/core';
import { AppearanceCard } from './appearance';
import { EngineCard } from './engine';
import { NotificationsCard } from './notifications';

@Component({
  selector: 'app-settings',
  imports: [AppearanceCard, EngineCard, NotificationsCard],
  host: { class: 'flex max-w-xl flex-col gap-4' },
  template: `<app-engine-card /><app-notifications-card /><app-appearance-card />`,
})
export class Settings {}
