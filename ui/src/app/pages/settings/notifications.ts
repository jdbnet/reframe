import { Component, inject, signal } from '@angular/core';
import { FormField, form } from '@angular/forms/signals';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmCardImports } from '@spartan-ng/helm/card';
import { HlmCheckboxImports } from '@spartan-ng/helm/checkbox';
import { HlmFieldImports } from '@spartan-ng/helm/field';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { Api, NotificationUpdate, Settings, errorMessage } from '../../core/api';
import { attempt } from '../../shared/attempt';

type Secret = 'webhookUrl' | 'discordUrl' | 'ntfyUrl' | 'ntfyToken' | 'gotifyToken';

/** Saved addresses and tokens are never sent back, so an empty box means "keep what is there". */
@Component({
  selector: 'app-notifications-card',
  imports: [FormField, HlmButtonImports, HlmCardImports, HlmCheckboxImports, HlmFieldImports, HlmInputImports],
  host: { class: 'block' },
  template: `
    <section hlmCard>
      <div hlmCardHeader>
        <h2 hlmCardTitle>Notifications</h2>
        <p hlmCardDescription>Saved addresses and tokens are encrypted and never shown again.</p>
      </div>
      <form hlmCardContent class="grid gap-4" (submit)="$event.preventDefault(); save()">
        @if (error()) {
          <p class="text-danger text-sm" role="alert">{{ error() }}</p>
        }
        <fieldset class="flex flex-wrap gap-4">
          <legend class="mb-2 text-sm font-medium">Send when a job</legend>
          @for (event of events; track event.value) {
            <label class="flex items-center gap-2 text-sm">
              <hlm-checkbox [checked]="chosen().includes(event.value)" (checkedChange)="toggle(event.value, $event)" />{{ event.label }}
            </label>
          }
        </fieldset>
        <div hlmField>
          <label hlmFieldLabel for="gotify">Gotify server</label>
          <input hlmInput id="gotify" type="url" placeholder="https://gotify.example.com" [formField]="fields.gotifyUrl" />
        </div>
        @for (secret of secrets; track secret.key) {
          <div hlmField>
            <label hlmFieldLabel [for]="secret.key">{{ secret.label }}</label>
            <div class="flex gap-2">
              <input
                hlmInput
                class="min-w-0 flex-1"
                type="password"
                autocomplete="off"
                [id]="secret.key"
                [formField]="fields[secret.key]"
                [placeholder]="removed().has(secret.key) ? 'Removed when you save' : saved()?.[secret.flag] ? 'Saved. Type to replace it' : ''"
              />
              @if (saved()?.[secret.flag] && !removed().has(secret.key)) {
                <button hlmBtn variant="outline" type="button" [attr.aria-label]="'Remove ' + secret.label" (click)="forget(secret.key)">Remove</button>
              }
            </div>
          </div>
        }
        <button hlmBtn type="submit" class="justify-self-end" [disabled]="!saved() || saving()">{{ saving() ? 'Saving…' : 'Save' }}</button>
      </form>
    </section>
  `,
})
export class NotificationsCard {
  private readonly api = inject(Api);

  readonly events = [
    { value: 'success', label: 'succeeds' },
    { value: 'skip', label: 'is skipped' },
    { value: 'failed', label: 'fails' },
  ];
  readonly secrets = [
    { key: 'gotifyToken', label: 'Gotify app token', flag: 'hasGotifyToken' },
    { key: 'ntfyUrl', label: 'ntfy topic address', flag: 'hasNtfyUrl' },
    { key: 'ntfyToken', label: 'ntfy token', flag: 'hasNtfyToken' },
    { key: 'discordUrl', label: 'Discord webhook address', flag: 'hasDiscordUrl' },
    { key: 'webhookUrl', label: 'Webhook address', flag: 'hasWebhookUrl' },
  ] as const;
  readonly model = signal(blank());
  readonly fields = form(this.model);
  readonly chosen = signal<string[]>([]);
  readonly removed = signal(new Set<Secret>());
  readonly saved = signal<Settings['notifications'] | null>(null);
  readonly saving = signal(false);
  readonly error = signal('');

  constructor() {
    void this.load();
  }

  async load(): Promise<void> {
    try {
      const { notifications } = await this.api.settings();
      this.saved.set(notifications);
      this.chosen.set(notifications.events ?? []);
      this.model.set({ ...blank(), gotifyUrl: notifications.gotifyUrl });
      this.removed.set(new Set());
      this.error.set('');
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the notification settings'));
    }
  }

  toggle(event: string, on: boolean): void {
    this.chosen.update((list) => (on ? [...new Set([...list, event])] : list.filter((e) => e !== event)));
  }

  forget(key: Secret): void {
    this.model.update((m) => ({ ...m, [key]: '' }));
    this.removed.update((set) => new Set(set).add(key));
  }

  async save(): Promise<void> {
    const model = this.model();
    const body: NotificationUpdate = { events: this.chosen(), gotifyUrl: model.gotifyUrl.trim() };
    for (const { key } of this.secrets) {
      if (model[key]) body[key] = model[key].trim();
      else if (this.removed().has(key)) body[key] = '';
    }
    this.saving.set(true);
    if (await attempt(() => this.api.saveNotifications(body), 'Could not save the notifications', 'Notifications saved')) await this.load();
    this.saving.set(false);
  }
}

function blank() {
  return { gotifyUrl: '', webhookUrl: '', discordUrl: '', ntfyUrl: '', ntfyToken: '', gotifyToken: '' };
}
