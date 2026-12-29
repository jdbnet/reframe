import { Component, computed, inject, model, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideBookmarkPlus, lucideTrash2 } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { Api, Preset, Profile } from '../core/api';
import { KINDS } from '../core/profile';
import { attempt } from './attempt';
import { Confirm } from './confirm';

/** Applies a named set of settings, or saves the current ones under a name. */
@Component({
  selector: 'app-preset-bar',
  imports: [Confirm, NgIcon, HlmButtonImports, HlmInputImports, HlmNativeSelectImports],
  providers: [provideIcons({ lucideBookmarkPlus, lucideTrash2 })],
  host: { class: 'bg-card flex flex-wrap items-center gap-2 rounded-lg border p-3' },
  template: `
    @if (naming()) {
      <form class="flex w-full flex-wrap items-center gap-2" (submit)="$event.preventDefault(); save()">
        <input hlmInput class="min-w-0 flex-1 basis-40" aria-label="Preset name" placeholder="Preset name" maxlength="60" [value]="name()" (input)="name.set(value($event))" />
        <button hlmBtn size="sm" type="submit" [disabled]="!name().trim() || saving()">{{ saving() ? 'Saving…' : 'Save' }}</button>
        <button hlmBtn size="sm" variant="ghost" type="button" (click)="naming.set(false)">Cancel</button>
      </form>
    } @else {
      <label class="sr-only" for="preset">Preset</label>
      <hlm-native-select class="min-w-0 flex-1" selectClass="w-full" selectId="preset" [value]="selected()" (valueChange)="apply($event ?? '')">
        <option hlmNativeSelectOption value="">Choose a preset…</option>
        @for (preset of presets(); track preset.id) {
          <option hlmNativeSelectOption [value]="preset.id">{{ preset.name }}</option>
        }
      </hlm-native-select>
      @if (current(); as preset) {
        @if (!preset.builtIn) {
          <button hlmBtn variant="ghost" size="icon-sm" type="button" aria-label="Delete preset" title="Delete preset" (click)="deleting.set(true)"><ng-icon name="lucideTrash2" /></button>
        }
      }
      <button hlmBtn variant="ghost" size="icon-sm" type="button" aria-label="Save these settings as a preset" title="Save these settings as a preset" (click)="name.set(current()?.builtIn === false ? current()!.name : ''); naming.set(true)">
        <ng-icon name="lucideBookmarkPlus" />
      </button>
    }
    <app-confirm [(open)]="deleting" title="Delete preset?" [description]="'This deletes the preset ' + (current()?.name ?? '') + '.'" (confirmed)="remove()" />
  `,
})
export class PresetBar {
  private readonly api = inject(Api);

  readonly profile = model.required<Profile>();
  readonly presets = signal<Preset[]>([]);
  /** The preset last applied, and what the settings looked like just after. */
  private readonly applied = signal<{ id: string; profile: Profile } | null>(null);
  /** Empty once anything has been changed by hand. */
  readonly selected = computed(() => (this.applied()?.profile === this.profile() ? this.applied()!.id : ''));
  readonly current = computed(() => this.presets().find((p) => p.id === this.selected()));
  readonly naming = signal(false);
  readonly name = signal('');
  readonly saving = signal(false);
  readonly deleting = signal(false);

  constructor() {
    void this.load();
  }

  apply(id: string): void {
    const preset = this.presets().find((p) => p.id === id);
    if (!preset) return;
    const next = { ...this.profile() };
    for (const { kind } of KINDS) {
      if (preset.profile[kind].enabled) Object.assign(next, { [kind]: preset.profile[kind] });
    }
    this.applied.set({ id, profile: next });
    this.profile.set(next);
  }

  async save(): Promise<void> {
    this.saving.set(true);
    await attempt(
      async () => {
        const preset = await this.api.savePreset(this.name(), this.profile());
        await this.load();
        this.applied.set({ id: preset.id, profile: this.profile() });
        this.naming.set(false);
      },
      'Could not save the preset',
      'Preset saved',
    );
    this.saving.set(false);
  }

  async remove(): Promise<void> {
    if (await attempt(() => this.api.deletePreset(this.selected()), 'Could not delete the preset', 'Preset deleted')) await this.load();
  }

  value = (event: Event) => (event.target as HTMLInputElement).value;

  private async load(): Promise<void> {
    await attempt(async () => this.presets.set(await this.api.presets()), 'Could not load the presets');
  }
}
