import { Component, computed, inject, signal } from '@angular/core';
import { FormField, form, max, min } from '@angular/forms/signals';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmCardImports } from '@spartan-ng/helm/card';
import { HlmFieldImports } from '@spartan-ng/helm/field';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { Api, errorMessage } from '../../core/api';
import { attempt } from '../../shared/attempt';

@Component({
  selector: 'app-engine-card',
  imports: [FormField, HlmButtonImports, HlmCardImports, HlmFieldImports, HlmInputImports, HlmNativeSelectImports],
  host: { class: 'block' },
  template: `
    <section hlmCard>
      <div hlmCardHeader>
        <h2 hlmCardTitle>Converting</h2>
        <p hlmCardDescription>How much this machine does at once.</p>
      </div>
      <form hlmCardContent class="grid gap-4" (submit)="$event.preventDefault(); save()">
        @if (error()) {
          <p class="text-danger text-sm" role="alert">{{ error() }}</p>
        }
        <fieldset class="grid gap-2">
          <legend class="mb-2 text-sm font-medium">Files at once</legend>
          <div class="grid grid-cols-3 gap-3">
            <div hlmField>
              <label hlmFieldLabel for="workers">Video</label>
              <input hlmInput id="workers" type="number" [formField]="engine.workers" />
            </div>
            <div hlmField>
              <label hlmFieldLabel for="audio-workers">Audio</label>
              <input hlmInput id="audio-workers" type="number" [formField]="engine.audioWorkers" />
            </div>
            <div hlmField>
              <label hlmFieldLabel for="image-workers">Images</label>
              <input hlmInput id="image-workers" type="number" [formField]="engine.imageWorkers" />
            </div>
          </div>
          <p class="text-muted-foreground text-xs">Each type has its own lane, so a long video does not hold up your photos. 0 leaves that type to other machines.</p>
        </fieldset>
        <div hlmField>
          <label hlmFieldLabel for="cores">CPU cores for encoding</label>
          <hlm-native-select selectId="cores" [value]="'' + model().cores" (valueChange)="setCores($event)">
            <option hlmNativeSelectOption value="0">All {{ cpuCount() || '' }}</option>
            @for (n of choices(); track n) {
              <option hlmNativeSelectOption [value]="'' + n">{{ n }}</option>
            }
          </hlm-native-select>
          <p hlmFieldDescription>Shared by every file being converted. Applies from the next file that starts.</p>
        </div>
        <p class="text-muted-foreground text-sm">
          Graphics encoders: {{ hardware() }}.
        </p>
        <div hlmField>
          <label hlmFieldLabel for="space">Keep this much disk free (GB)</label>
          <input hlmInput id="space" type="number" [formField]="engine.minFreeGb" />
          <p hlmFieldDescription>Jobs that would leave less than this fail instead of filling the disk.</p>
        </div>
        @if (paths()) {
          <p class="text-muted-foreground font-mono text-xs break-all">{{ paths() }}</p>
        }
        <button hlmBtn type="submit" class="justify-self-end" [disabled]="!loaded() || saving() || engine().invalid()">{{ saving() ? 'Saving…' : 'Save' }}</button>
      </form>
    </section>
  `,
})
export class EngineCard {
  private readonly api = inject(Api);

  readonly model = signal({ workers: 1, audioWorkers: 2, imageWorkers: 2, cores: 0, minFreeGb: 1 });
  readonly engine = form(this.model, (path) => {
    for (const count of [path.workers, path.audioWorkers, path.imageWorkers]) {
      min(count, 0);
      max(count, 16);
    }
    min(path.minFreeGb, 0);
  });
  readonly paths = signal('');
  readonly hardware = signal('looking…');
  readonly cpuCount = signal(0);
  /** Every count below "all", plus a saved one this machine no longer has. */
  readonly choices = computed(() => {
    const list = Array.from({ length: Math.max(0, this.cpuCount() - 1) }, (_, i) => i + 1);
    const saved = this.model().cores;
    return saved && !list.includes(saved) ? [...list, saved] : list;
  });
  readonly loaded = signal(false);
  readonly saving = signal(false);
  readonly error = signal('');

  constructor() {
    void this.load();
    this.api.hardware().then(
      (list) => this.hardware.set(list.map((h) => h.name).join(', ') || 'none found, so the processor does all the work'),
      () => this.hardware.set('could not be checked'),
    );
  }

  async load(): Promise<void> {
    try {
      const settings = await this.api.settings();
      this.cpuCount.set(settings.cpuCount);
      this.model.set(settings.engine);
      this.paths.set(`ffmpeg: ${settings.ffmpegPath}. Working folder: ${settings.tempDir}.`);
      this.loaded.set(true);
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the settings'));
    }
  }

  setCores(value: string | null | undefined): void {
    this.model.update((m) => ({ ...m, cores: Number(value) || 0 }));
  }

  async save(): Promise<void> {
    this.saving.set(true);
    await attempt(() => this.api.saveEngine(this.model()), 'Could not save the settings', 'Settings saved');
    this.saving.set(false);
  }
}
