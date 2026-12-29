import { Component, DestroyRef, ElementRef, afterRenderEffect, computed, inject, signal, viewChild } from '@angular/core';
import { provideIcons } from '@ng-icons/core';
import { lucideScrollText } from '@ng-icons/lucide';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { Api, LogEntry, errorMessage } from '../../core/api';
import { Live } from '../../core/live';
import { EmptyState } from '../../shared/empty-state';

const LEVELS = ['debug', 'info', 'warn', 'error'];
const time = new Intl.DateTimeFormat('en-GB', { dateStyle: 'short', timeStyle: 'medium' });

@Component({
  selector: 'app-logs',
  imports: [EmptyState, HlmNativeSelectImports],
  providers: [provideIcons({ lucideScrollText })],
  host: { class: 'flex flex-col gap-3' },
  template: `
    <div class="flex items-center gap-2">
      <hlm-native-select selectId="level" [value]="level()" (valueChange)="level.set($event ?? '')">
        <option hlmNativeSelectOption value="">Everything</option>
        <option hlmNativeSelectOption value="warn">Warnings and errors</option>
        <option hlmNativeSelectOption value="error">Errors only</option>
      </hlm-native-select>
      <p class="text-muted-foreground text-xs">New lines appear as they happen. The last 2,000 are kept until restart.</p>
    </div>
    @if (error()) {
      <p class="text-danger text-sm" role="alert">{{ error() }}</p>
    }
    @if (shown().length) {
      <div #box class="bg-card max-h-[65svh] overflow-auto rounded-lg border p-3 font-mono text-xs" (scroll)="scrolled()" tabindex="0" role="log" aria-label="Log lines">
        @for (entry of shown(); track entry.id) {
          <p class="break-all">
            <span class="text-muted-foreground">{{ format(entry.time) }}</span>
            <span [class.text-danger]="entry.level === 'error'" [class.text-warning]="entry.level === 'warn'"> {{ entry.level }} {{ entry.message }}</span>
          </p>
        }
      </div>
    } @else if (!error()) {
      <app-empty icon="lucideScrollText" title="Nothing to show" description="No log lines at this level yet." />
    }
  `,
})
export class Logs {
  private readonly api = inject(Api);
  private readonly box = viewChild<ElementRef<HTMLElement>>('box');
  private follow = true;

  readonly entries = signal<LogEntry[]>([]);
  readonly level = signal('');
  readonly error = signal('');
  readonly shown = computed(() => {
    const least = LEVELS.indexOf(this.level());
    return least < 0 ? this.entries() : this.entries().filter((e) => LEVELS.indexOf(e.level) >= least);
  });

  constructor() {
    const destroy = inject(DestroyRef);
    const live = inject(Live);
    live.on('log', (entry: LogEntry) => this.merge([entry]), destroy);
    live.on('open', () => void this.load(), destroy);
    void this.load();
    // Stay at the newest line unless the reader has scrolled up.
    afterRenderEffect(() => {
      this.shown();
      const box = this.box()?.nativeElement;
      if (box && this.follow) box.scrollTop = box.scrollHeight;
    });
  }

  async load(): Promise<void> {
    try {
      this.merge(await this.api.logs());
      this.error.set('');
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the log'));
    }
  }

  scrolled(): void {
    const box = this.box()!.nativeElement;
    this.follow = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
  }

  format = (ms: number) => time.format(ms);

  private merge(more: LogEntry[]): void {
    this.entries.update((current) => {
      const byId = new Map(current.map((e) => [e.id, e]));
      for (const entry of more) byId.set(entry.id, entry);
      return [...byId.values()].sort((a, b) => a.id - b.id).slice(-2000);
    });
  }
}
