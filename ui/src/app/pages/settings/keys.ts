import { Component, inject, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideCopy, lucideTrash2 } from '@ng-icons/lucide';
import { toast } from '@spartan-ng/brain/sonner';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmCardImports } from '@spartan-ng/helm/card';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { Api, ApiKey, errorMessage } from '../../core/api';
import { when } from '../../core/format';
import { Session } from '../../core/session';
import { attempt } from '../../shared/attempt';
import { Confirm } from '../../shared/confirm';

/** Keys for the command line client and for other machines that convert. */
@Component({
  selector: 'app-keys-card',
  imports: [Confirm, NgIcon, HlmButtonImports, HlmCardImports, HlmInputImports, HlmNativeSelectImports],
  providers: [provideIcons({ lucideCopy, lucideTrash2 })],
  host: { class: 'block empty:hidden' },
  template: `
    @if (!session.desktop()) {
      <section hlmCard>
        <div hlmCardHeader>
          <h2 hlmCardTitle>Other machines and scripts</h2>
          <p hlmCardDescription>A worker key lets another computer convert files from this queue. A command line key lets a script add to it.</p>
        </div>
        <div hlmCardContent class="flex flex-col gap-3">
          @if (error()) {
            <p class="text-danger text-sm" role="alert">{{ error() }}</p>
          }

          @if (secret(); as s) {
            <div class="bg-muted flex flex-col gap-2 rounded-md p-3" role="status">
              <p class="text-sm font-medium">Copy this key now. It is not shown again.</p>
              <div class="flex items-start gap-2">
                <code class="min-w-0 flex-1 font-mono text-xs break-all">{{ s.key }}</code>
                <button hlmBtn variant="outline" size="icon-sm" type="button" aria-label="Copy the key" title="Copy" (click)="copy(s.key)"><ng-icon name="lucideCopy" /></button>
              </div>
              <p class="text-muted-foreground text-xs">{{ s.role === 'worker' ? 'On the other machine, run:' : 'Then, for example:' }}</p>
              <code class="font-mono text-xs break-all">{{ example(s.role) }}</code>
              <button hlmBtn variant="ghost" size="sm" type="button" class="self-end" (click)="secret.set(null)">Done</button>
            </div>
          }

          @if (keys().length) {
            <ul class="divide-y rounded-md border">
              @for (key of keys(); track key.id) {
                <li class="flex items-center gap-2 px-3 py-2">
                  <div class="min-w-0 flex-1">
                    <p class="truncate text-sm font-medium">{{ key.name }}</p>
                    <p class="text-muted-foreground truncate text-xs">{{ key.role === 'worker' ? 'Worker' : 'Command line' }} · {{ key.lastUsed ? 'last used ' + date(key.lastUsed) : 'never used' }}</p>
                  </div>
                  <button hlmBtn variant="ghost" size="icon-sm" type="button" [attr.aria-label]="'Delete ' + key.name" title="Delete" (click)="ask(key)"><ng-icon name="lucideTrash2" /></button>
                </li>
              }
            </ul>
          }

          <form class="flex flex-wrap gap-2" (submit)="$event.preventDefault(); create()">
            <input hlmInput class="min-w-0 flex-1 basis-32" aria-label="Key name" placeholder="Name, such as the machine" maxlength="60" [value]="name()" (input)="name.set(value($event))" />
            <label class="sr-only" for="key-role">What the key is for</label>
            <hlm-native-select selectId="key-role" [value]="role()" (valueChange)="role.set($any($event))">
              <option hlmNativeSelectOption value="worker">Worker</option>
              <option hlmNativeSelectOption value="client">Command line</option>
            </hlm-native-select>
            <button hlmBtn type="submit" [disabled]="!name().trim() || creating()">{{ creating() ? 'Creating…' : 'Create' }}</button>
          </form>
        </div>
      </section>
      <app-confirm [(open)]="deleting" title="Delete key?" [description]="'Anything using ' + (doomed()?.name ?? 'this key') + ' stops working.'" (confirmed)="remove()" />
    }
  `,
})
export class KeysCard {
  private readonly api = inject(Api);
  readonly session = inject(Session);

  readonly keys = signal<ApiKey[]>([]);
  readonly error = signal('');
  readonly name = signal('');
  readonly role = signal<ApiKey['role']>('worker');
  readonly creating = signal(false);
  readonly secret = signal<{ key: string; role: ApiKey['role'] } | null>(null);
  readonly deleting = signal(false);
  readonly doomed = signal<ApiKey | null>(null);
  readonly date = when;

  constructor() {
    void this.load();
  }

  example(role: ApiKey['role']): string {
    return role === 'worker'
      ? `REFRAME_WORKER_KEY=… reframe worker --server ${location.origin}`
      : `REFRAME_API_KEY=… reframe status --server ${location.origin}`;
  }

  async create(): Promise<void> {
    this.creating.set(true);
    const role = this.role();
    await attempt(async () => {
      const { key } = await this.api.createKey(this.name(), role);
      this.secret.set({ key, role });
      this.name.set('');
      await this.load();
    }, 'Could not create the key');
    this.creating.set(false);
  }

  async copy(key: string): Promise<void> {
    // The clipboard is only there over HTTPS or on this machine.
    try {
      await navigator.clipboard.writeText(key);
      toast.success('Key copied');
    } catch {
      toast.error('Could not copy it. Select the key and copy it by hand.');
    }
  }

  ask(key: ApiKey): void {
    this.doomed.set(key);
    this.deleting.set(true);
  }

  async remove(): Promise<void> {
    if (await attempt(() => this.api.deleteKey(this.doomed()!.id), 'Could not delete the key', 'Key deleted')) await this.load();
  }

  value = (event: Event) => (event.target as HTMLInputElement).value;

  private async load(): Promise<void> {
    try {
      this.keys.set(await this.api.keys());
      this.error.set('');
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the keys'));
    }
  }
}
