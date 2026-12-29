import { Component, DestroyRef, inject, linkedSignal, signal } from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmCardImports } from '@spartan-ng/helm/card';
import { HlmFieldImports } from '@spartan-ng/helm/field';
import { applyAccent } from '../../core/accent';
import { Appearance } from '../../core/appearance';
import { attempt } from '../../shared/attempt';
import { ColorPicker } from '../../shared/color-picker';

@Component({
  selector: 'app-appearance-card',
  imports: [ColorPicker, HlmButtonImports, HlmCardImports, HlmFieldImports],
  host: { class: 'block' },
  template: `
    <section hlmCard>
      <div hlmCardHeader>
        <h2 hlmCardTitle>Appearance</h2>
        <p hlmCardDescription>The theme is remembered by this browser. The accent colour applies to everyone.</p>
      </div>
      <div hlmCardContent class="grid gap-6">
        <div hlmField>
          <span hlmFieldLabel id="theme-label">Theme</span>
          <div class="flex gap-2" role="group" aria-labelledby="theme-label">
            <button hlmBtn type="button" [variant]="appearance.dark() ? 'outline' : 'default'" [attr.aria-pressed]="!appearance.dark()" (click)="appearance.setDark(false)">Light</button>
            <button hlmBtn type="button" [variant]="appearance.dark() ? 'default' : 'outline'" [attr.aria-pressed]="appearance.dark()" (click)="appearance.setDark(true)">Dark</button>
          </div>
        </div>
        <div hlmField>
          <label hlmFieldLabel for="accent">Accent colour</label>
          <app-color-picker buttonId="accent" [value]="draft()" (valueChange)="preview($event)" />
        </div>
        <div class="flex flex-wrap justify-end gap-2">
          <button hlmBtn variant="ghost" type="button" class="me-auto" [disabled]="!draft()" (click)="preview('')">Use default</button>
          <button hlmBtn type="button" [disabled]="saving() || draft() === appearance.accent()" (click)="save()">{{ saving() ? 'Saving…' : 'Save' }}</button>
        </div>
      </div>
    </section>
  `,
})
export class AppearanceCard {
  readonly appearance = inject(Appearance);
  readonly draft = linkedSignal(() => this.appearance.accent());
  readonly saving = signal(false);

  constructor() {
    // Drop an unsaved preview when leaving the page.
    inject(DestroyRef).onDestroy(() => applyAccent(this.appearance.accent()));
  }

  preview(accent: string): void {
    this.draft.set(accent);
    applyAccent(accent);
  }

  async save(): Promise<void> {
    this.saving.set(true);
    await attempt(() => this.appearance.saveAccent(this.draft()), 'Could not save the colour', 'Accent colour saved');
    this.saving.set(false);
  }
}
