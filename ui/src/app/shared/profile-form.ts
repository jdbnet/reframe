import { Component, computed, inject, model, input, signal } from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmFieldImports } from '@spartan-ng/helm/field';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { HlmSwitchImports } from '@spartan-ng/helm/switch';
import { Api, Hardware, Kind, Profile, errorMessage } from '../core/api';
import { AUDIO_CODECS, AV1_PRESETS, PRESETS } from '../core/profile';
import { LanguagePicker } from './language-picker';

/** Every setting for one type of file. */
@Component({
  selector: 'app-profile-form',
  imports: [LanguagePicker, HlmButtonImports, HlmFieldImports, HlmInputImports, HlmNativeSelectImports, HlmSwitchImports],
  host: { class: 'block' },
  templateUrl: './profile-form.html',
})
export class ProfileForm {
  private readonly api = inject(Api);

  readonly profile = model.required<Profile>();
  readonly kind = input.required<Kind>();
  /** Keeps element ids unique when the form appears twice. */
  readonly prefix = input('p');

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

  readonly command = signal('');

  patch<K extends Kind>(kind: K, changes: Partial<Profile[K]>): void {
    this.command.set('');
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

  async preview(): Promise<void> {
    try {
      this.command.set((await this.api.preview(this.kind(), this.profile())).command);
    } catch (err) {
      this.command.set(errorMessage(err, 'Could not build the command'));
    }
  }

  value = (event: Event) => (event.target as HTMLInputElement).value;
  number = (event: Event) => Number((event.target as HTMLInputElement).value) || 0;
  toNumber = (value: string | null | undefined) => Number(value) || 0;
}
