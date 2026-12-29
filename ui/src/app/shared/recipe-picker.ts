import { Component, computed, inject, input, model, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideBookmarkPlus, lucideFilm, lucideImage, lucideMusic, lucideSlidersHorizontal, lucideTrash2 } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { HlmSwitchImports } from '@spartan-ng/helm/switch';
import { Api } from '../core/api';
import { KINDS, matching, recipesFor } from '../core/profile';
import { Kind, Preset, Profile } from '../core/types';
import { attempt } from './attempt';
import { Confirm } from './confirm';
import { ProfileForm } from './profile-form';

/**
 * What to do with each type of file: pick a ready-made choice, or open the settings behind it.
 * The choice shown is worked out from the settings, so it stays truthful after any change.
 */
@Component({
  selector: 'app-recipe-picker',
  imports: [Confirm, NgIcon, ProfileForm, HlmButtonImports, HlmInputImports, HlmNativeSelectImports, HlmSwitchImports],
  providers: [provideIcons({ lucideBookmarkPlus, lucideFilm, lucideImage, lucideMusic, lucideSlidersHorizontal, lucideTrash2 })],
  host: { class: 'flex flex-col gap-4' },
  template: `
    @for (item of shown(); track item.kind) {
      @let section = profile()[item.kind];
      @let current = chosen()[item.kind];
      <fieldset class="bg-card @container rounded-lg border p-4">
        <legend class="sr-only">{{ item.label }}</legend>
        <div class="flex items-center gap-3">
          <ng-icon [name]="item.icon" class="text-muted-foreground" aria-hidden="true" />
          <label class="min-w-0 flex-1" [for]="prefix() + item.kind">
            <span class="block text-sm font-medium">{{ item.label }}</span>
            @if (notes()[item.kind]; as note) {
              <span class="text-muted-foreground block text-xs">{{ note }}</span>
            }
          </label>
          <hlm-switch [inputId]="prefix() + item.kind" [checked]="section.enabled" (checkedChange)="enable(item.kind, $event)" />
        </div>

        @if (section.enabled) {
          @if (compact()) {
            <div class="mt-3">
              <label class="sr-only" [for]="prefix() + item.kind + 'recipe'">{{ item.label }}: what to do</label>
              <hlm-native-select class="w-full" selectClass="w-full" [selectId]="prefix() + item.kind + 'recipe'" [value]="current?.id ?? ''" (valueChange)="pick(item.kind, $event ?? '')">
                @if (!current) {
                  <option hlmNativeSelectOption value="">Your own settings</option>
                }
                @for (recipe of recipes()[item.kind]; track recipe.id) {
                  <option hlmNativeSelectOption [value]="recipe.id">{{ recipe.name }}</option>
                }
              </hlm-native-select>
              @if (current?.description) {
                <p class="text-muted-foreground mt-1.5 text-xs">{{ current!.description }}</p>
              }
            </div>
          } @else {
            <div class="mt-3 grid gap-2 @lg:grid-cols-2" role="radiogroup" [attr.aria-label]="item.label + ': what to do'">
              @for (recipe of recipes()[item.kind]; track recipe.id; let first = $first) {
                <label class="has-checked:border-primary has-checked:bg-primary/5 hover:bg-muted/60 flex cursor-pointer gap-3 rounded-md border p-3 transition-colors">
                  <input type="radio" class="accent-primary mt-0.5 shrink-0" [name]="prefix() + item.kind" [value]="recipe.id" [checked]="current?.id === recipe.id" (change)="pick(item.kind, recipe.id)" />
                  <span class="min-w-0">
                    <span class="flex flex-wrap items-center gap-x-2 text-sm font-medium">
                      {{ recipe.name }}
                      @if (first) {
                        <span class="text-primary text-xs font-normal">Suggested</span>
                      }
                    </span>
                    <span class="text-muted-foreground block text-xs">{{ recipe.description || 'Saved by you' }}</span>
                  </span>
                </label>
              }
              @if (!current) {
                <p class="border-primary bg-primary/5 rounded-md border p-3 text-sm font-medium">Your own settings</p>
              }
            </div>
          }

          <div class="mt-2 flex flex-wrap items-center gap-1">
            <button hlmBtn variant="ghost" size="sm" type="button" [attr.aria-expanded]="open()[item.kind] ?? false" (click)="toggle(item.kind)">
              <ng-icon name="lucideSlidersHorizontal" aria-hidden="true" />{{ open()[item.kind] ? 'Hide settings' : 'Adjust settings' }}
            </button>
            @if (!current && naming() !== item.kind) {
              <button hlmBtn variant="ghost" size="sm" type="button" (click)="name.set(''); naming.set(item.kind)">
                <ng-icon name="lucideBookmarkPlus" aria-hidden="true" />Save as preset
              </button>
            }
            @if (current && !current.builtIn) {
              <button hlmBtn variant="ghost" size="sm" type="button" (click)="doomed.set(current); deleting.set(true)">
                <ng-icon name="lucideTrash2" aria-hidden="true" />Delete preset
              </button>
            }
          </div>

          @if (naming() === item.kind) {
            <form class="mt-2 flex flex-wrap items-center gap-2" (submit)="$event.preventDefault(); save(item.kind)">
              <input hlmInput class="min-w-0 flex-1 basis-40" aria-label="Preset name" placeholder="Preset name" maxlength="60" [value]="name()" (input)="name.set(value($event))" />
              <button hlmBtn size="sm" type="submit" [disabled]="!name().trim() || saving()">{{ saving() ? 'Saving…' : 'Save' }}</button>
              <button hlmBtn size="sm" variant="ghost" type="button" (click)="naming.set('')">Cancel</button>
            </form>
          }

          @if (open()[item.kind]) {
            <app-profile-form class="mt-2 border-t pt-4" [(profile)]="profile" [kind]="item.kind" [prefix]="prefix() + item.kind" />
          }
        }
      </fieldset>
    }
    <app-confirm [(open)]="deleting" title="Delete preset?" [description]="'This deletes the preset ' + (doomed()?.name ?? '') + '.'" (confirmed)="remove()" />
  `,
})
export class RecipePicker {
  private readonly api = inject(Api);

  readonly profile = model.required<Profile>();
  readonly kinds = input<Kind[]>(['video', 'image', 'audio']);
  /** A line under each type's name, such as what was found. */
  readonly notes = input<Partial<Record<Kind, string>>>({});
  /** A drop-down instead of cards, for narrow columns. */
  readonly compact = input(false);
  /** Keeps element ids unique. */
  readonly prefix = input('r');

  readonly presets = signal<Preset[]>([]);
  readonly shown = computed(() => this.kinds().map((kind) => KINDS.find((k) => k.kind === kind)!));
  readonly recipes = computed(() => recipesFor(this.presets()));
  readonly chosen = computed(() => {
    const recipes = this.recipes();
    const profile = this.profile();
    return {
      video: matching(recipes.video, 'video', profile),
      image: matching(recipes.image, 'image', profile),
      audio: matching(recipes.audio, 'audio', profile),
    };
  });
  readonly open = signal<Partial<Record<Kind, boolean>>>({});
  readonly naming = signal<Kind | ''>('');
  readonly name = signal('');
  readonly saving = signal(false);
  readonly deleting = signal(false);
  readonly doomed = signal<Preset | null>(null);

  constructor() {
    void this.load();
  }

  enable(kind: Kind, enabled: boolean): void {
    this.profile.update((p) => ({ ...p, [kind]: { ...p[kind], enabled } }));
  }

  pick(kind: Kind, id: string): void {
    const recipe = this.recipes()[kind].find((r) => r.id === id);
    if (recipe) this.profile.update((p) => ({ ...p, [kind]: { ...recipe.profile[kind], enabled: true } }));
  }

  toggle(kind: Kind): void {
    this.open.update((o) => ({ ...o, [kind]: !o[kind] }));
  }

  /** A preset saved here holds just the one type. */
  async save(kind: Kind): Promise<void> {
    this.saving.set(true);
    await attempt(
      async () => {
        const profile = this.profile();
        const only = {
          video: { ...profile.video, enabled: kind === 'video' },
          image: { ...profile.image, enabled: kind === 'image' },
          audio: { ...profile.audio, enabled: kind === 'audio' },
        };
        await this.api.savePreset(this.name(), only);
        await this.load();
        this.naming.set('');
      },
      'Could not save the preset',
      'Preset saved',
    );
    this.saving.set(false);
  }

  async remove(): Promise<void> {
    if (await attempt(() => this.api.deletePreset(this.doomed()!.id), 'Could not delete the preset', 'Preset deleted')) await this.load();
  }

  value = (event: Event) => (event.target as HTMLInputElement).value;

  private async load(): Promise<void> {
    await attempt(async () => this.presets.set(await this.api.presets()), 'Could not load the presets');
  }
}
