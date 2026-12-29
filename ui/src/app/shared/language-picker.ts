import { Component, computed, input, model } from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';

/** ffprobe reports ISO 639-2, which has two codes for some languages; both are kept together. */
const LANGUAGES = [
  { value: 'eng', label: 'English' },
  { value: 'fre,fra', label: 'French' },
  { value: 'ger,deu', label: 'German' },
  { value: 'spa', label: 'Spanish' },
  { value: 'ita', label: 'Italian' },
  { value: 'por', label: 'Portuguese' },
  { value: 'dut,nld', label: 'Dutch' },
  { value: 'jpn', label: 'Japanese' },
  { value: 'kor', label: 'Korean' },
  { value: 'chi,zho', label: 'Chinese' },
  { value: 'hin', label: 'Hindi' },
  { value: 'rus', label: 'Russian' },
];

/** Chooses which language tracks to keep. An empty value keeps them all. */
@Component({
  selector: 'app-language-picker',
  imports: [HlmButtonImports],
  host: { class: 'flex flex-wrap gap-1.5', role: 'group', '[attr.aria-label]': 'label()' },
  template: `
    <button hlmBtn size="xs" type="button" [variant]="value() === '' ? 'default' : 'outline'" [attr.aria-pressed]="value() === ''" (click)="value.set('')">All</button>
    @if (allowNone()) {
      <button hlmBtn size="xs" type="button" [variant]="value() === 'none' ? 'default' : 'outline'" [attr.aria-pressed]="value() === 'none'" (click)="value.set('none')">None</button>
    }
    @for (language of languages; track language.value) {
      @let on = chosen().has(language.value.split(',')[0]);
      <button hlmBtn size="xs" type="button" [variant]="on ? 'default' : 'outline'" [attr.aria-pressed]="on" (click)="toggle(language.value)">{{ language.label }}</button>
    }
  `,
})
export class LanguagePicker {
  readonly value = model.required<string>();
  readonly label = input.required<string>();
  readonly allowNone = input(false);
  readonly languages = LANGUAGES;
  readonly chosen = computed(() => new Set(this.value() === 'none' ? [] : this.value().split(',').filter(Boolean)));

  toggle(codes: string): void {
    const next = new Set(this.chosen());
    const all = codes.split(',');
    const on = next.has(all[0]);
    for (const code of all) {
      if (on) next.delete(code);
      else next.add(code);
    }
    this.value.set([...next].join(','));
  }
}
