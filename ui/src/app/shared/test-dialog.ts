import { Component, DestroyRef, computed, effect, inject, input, model, signal, untracked } from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmDialogImports } from '@spartan-ng/helm/dialog';
import { HlmProgressImports } from '@spartan-ng/helm/progress';
import { Api, Profile, TestConversion, errorMessage } from '../core/api';
import { baseName, bytes } from '../core/format';

/** Converts a short sample of one file and shows it beside the original. */
@Component({
  selector: 'app-test-dialog',
  imports: [HlmButtonImports, HlmDialogImports, HlmProgressImports],
  template: `
    <hlm-dialog [state]="open() ? 'open' : 'closed'" (stateChanged)="open.set($event === 'open')">
      <hlm-dialog-content *hlmDialogPortal class="max-h-[92dvh] overflow-y-auto sm:max-w-4xl">
        <hlm-dialog-header>
          <h2 hlmDialogTitle>Test encode</h2>
          <p hlmDialogDescription class="break-all">{{ name() }}</p>
        </hlm-dialog-header>

        @if (error()) {
          <p class="text-danger text-sm" role="alert">{{ error() }}</p>
        } @else if (result(); as r) {
          <dl class="grid grid-cols-3 gap-2 text-center">
            <div class="bg-muted rounded-md p-2">
              <dt class="text-muted-foreground text-xs">Now</dt>
              <dd class="font-medium tabular-nums">{{ size(r.originalSize) }}</dd>
            </div>
            <div class="bg-muted rounded-md p-2">
              <dt class="text-muted-foreground text-xs">{{ r.seconds ? 'Converted, about' : 'Converted' }}</dt>
              <dd class="font-medium tabular-nums">{{ size(r.estimate) }}</dd>
            </div>
            <div class="bg-muted rounded-md p-2">
              <dt class="text-muted-foreground text-xs">{{ r.estimate <= r.originalSize ? 'Saved' : 'Larger by' }}</dt>
              <dd class="font-medium tabular-nums">{{ change() }}</dd>
            </div>
          </dl>
          @if (r.seconds) {
            <p class="text-muted-foreground text-xs">Worked out from a {{ r.seconds.toFixed(0) }} second sample from the middle, so treat it as a guide.</p>
          }
          @if (r.note) {
            <p class="text-muted-foreground text-xs">{{ r.note }}</p>
          }

          @if (r.kind === 'audio') {
            <div class="flex flex-col gap-1">
              <span class="text-sm">Listen to the result</span>
              <audio controls class="w-full" [src]="file('after')"></audio>
            </div>
          } @else if (r.hasBefore && r.hasAfter) {
            <figure class="flex flex-col gap-2">
              <div class="bg-muted relative overflow-hidden rounded-md">
                <img [src]="file('before')" alt="Original" class="block max-h-[55dvh] w-full object-contain" />
                <img [src]="file('after')" alt="Converted" class="absolute inset-0 size-full object-contain" [style.clip-path]="'inset(0 0 0 ' + split() + '%)'" />
                <span class="bg-primary pointer-events-none absolute inset-y-0 w-0.5" [style.left.%]="split()" aria-hidden="true"></span>
              </div>
              <input type="range" min="0" max="100" class="accent-primary w-full" aria-label="Compare original and converted" [value]="split()" (input)="split.set(number($event))" />
              <figcaption class="text-muted-foreground flex justify-between text-xs">
                <span>Original on the left</span>
                <span>Converted on the right</span>
              </figcaption>
            </figure>
          }
        } @else {
          <div class="flex flex-col gap-2" role="status">
            <p class="text-sm">Converting a sample…</p>
            <hlm-progress [value]="progress()" aria-label="Test progress"><hlm-progress-indicator /></hlm-progress>
          </div>
        }

        <hlm-dialog-footer>
          <button hlmBtn variant="outline" type="button" (click)="open.set(false)">Close</button>
        </hlm-dialog-footer>
      </hlm-dialog-content>
    </hlm-dialog>
  `,
})
export class TestDialog {
  private readonly api = inject(Api);

  readonly open = model(false);
  readonly path = input.required<string>();
  readonly profile = input.required<Profile>();

  readonly name = computed(() => baseName(this.path()));
  readonly result = signal<TestConversion | null>(null);
  readonly progress = signal(0);
  readonly error = signal('');
  readonly split = signal(50);
  readonly change = computed(() => {
    const r = this.result();
    if (!r?.originalSize) return '';
    const difference = Math.abs(r.originalSize - r.estimate);
    return `${bytes(difference)} (${Math.round((difference / r.originalSize) * 100)}%)`;
  });
  readonly size = bytes;
  private id = '';
  /** Changes whenever the dialog opens or closes, so late replies are ignored. */
  private run = 0;
  private timer?: ReturnType<typeof setTimeout>;

  constructor() {
    effect(() => {
      const open = this.open();
      untracked(() => (open ? void this.start() : this.stop()));
    });
    inject(DestroyRef).onDestroy(() => this.stop());
  }

  file = (which: 'before' | 'after') => `/api/v1/preview/test/${this.result()?.id}/${which}`;
  number = (event: Event) => Number((event.target as HTMLInputElement).value);

  private async start(): Promise<void> {
    const run = ++this.run;
    this.result.set(null);
    this.error.set('');
    this.progress.set(0);
    this.split.set(50);
    try {
      const { id } = await this.api.startTest(this.path(), this.profile());
      if (run !== this.run) return;
      this.id = id;
      await this.poll(run);
    } catch (err) {
      if (run === this.run) this.error.set(errorMessage(err, 'Could not run the test'));
    }
  }

  private async poll(run: number): Promise<void> {
    const test = await this.api.getTest(this.id);
    if (run !== this.run) return;
    this.progress.set(test.progress);
    if (test.status === 'done') this.result.set(test);
    else if (test.status === 'failed') this.error.set(test.error);
    else {
      this.timer = setTimeout(() => {
        this.poll(run).catch((err) => this.error.set(errorMessage(err, 'Lost track of the test')));
      }, 800);
    }
  }

  private stop(): void {
    this.run++;
    clearTimeout(this.timer);
    if (this.id) this.api.stopTest(this.id).catch(() => undefined);
    this.id = '';
  }
}
