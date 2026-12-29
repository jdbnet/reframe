import { Component, computed, inject, model, input, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideFilm, lucideImage, lucideMusic } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmFieldImports } from '@spartan-ng/helm/field';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { HlmSwitchImports } from '@spartan-ng/helm/switch';
import { Api, Hardware, Kind, Profile, errorMessage } from '../core/api';
import { AUDIO_CODECS, AV1_PRESETS, KINDS, PRESETS } from '../core/profile';
import { LanguagePicker } from './language-picker';
import { PresetBar } from './preset-bar';

/** The conversion settings used by one-off jobs and watch folders. */
@Component({
  selector: 'app-profile-form',
  imports: [NgIcon, LanguagePicker, PresetBar, HlmButtonImports, HlmFieldImports, HlmInputImports, HlmNativeSelectImports, HlmSwitchImports],
  providers: [provideIcons({ lucideFilm, lucideImage, lucideMusic })],
  host: { class: 'flex flex-col gap-4' },
  templateUrl: './profile-form.html',
})
export class ProfileForm {
  private readonly api = inject(Api);

  readonly profile = model.required<Profile>();
  /** Which types to offer. */
  readonly kinds = input<Kind[]>(['image', 'audio', 'video']);
  /** Keeps element ids unique when the form appears twice. */
  readonly prefix = input('p');

  readonly meta = KINDS;
  readonly audioCodecs = AUDIO_CODECS;
  readonly presets = PRESETS;
  readonly av1Presets = AV1_PRESETS;
  readonly hardware = signal<Hardware[]>([]);
  /** The graphics encoders that can produce the chosen codec. */
  readonly encoders = computed(() => this.hardware().filter((h) => h.codecs.includes(this.profile().video.videoCodec)));

  constructor() {
    // Without the list only the processor is offered, which always works.
    this.api.hardware().then(
      (list) => this.hardware.set(list),
      () => undefined,
    );
  }

  readonly command = signal<{ kind: Kind; text: string } | null>(null);

  patch<K extends Kind>(kind: K, changes: Partial<Profile[K]>): void {
    this.command.set(null);
    this.profile.update((p) => ({ ...p, [kind]: { ...p[kind], ...changes } }));
  }

  audioCodec(value: string): void {
    const codec = AUDIO_CODECS.find((c) => c.value === value);
    this.patch('audio', { codec: value, container: codec?.container ?? '', bitrate: codec?.bitrate ?? '' });
  }

  videoCodec(value: string): void {
    const av1 = value === 'libsvtav1';
    // Copying the picture cannot change it, so those choices are cleared rather than left hidden.
    const copied = value === 'copy' ? { hardware: '', resolution: '', fps: 0, hdr: '', deinterlace: false, cropBars: false, targetQuality: 0 } : {};
    this.patch('video', { videoCodec: value, preset: av1 ? '8' : 'medium', crf: av1 ? '35' : value === 'libx264' ? '20' : '22', tune: '', profile: '', ...copied });
  }

  async preview(kind: Kind): Promise<void> {
    try {
      this.command.set({ kind, text: (await this.api.preview(kind, this.profile())).command });
    } catch (err) {
      this.command.set({ kind, text: errorMessage(err, 'Could not build the command') });
    }
  }

  value = (event: Event) => (event.target as HTMLInputElement).value;
  number = (event: Event) => Number((event.target as HTMLInputElement).value) || 0;
  toNumber = (value: string | null | undefined) => Number(value) || 0;
}
