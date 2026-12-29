import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { toast } from '@spartan-ng/brain/sonner';
import { lucideDownload, lucideHistory, lucideRotateCcw, lucideTrash2 } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { HlmSkeletonImports } from '@spartan-ng/helm/skeleton';
import { Api, HistoryPage, Job, errorMessage } from '../../core/api';
import { Live } from '../../core/live';
import { KINDS } from '../../core/profile';
import { Session } from '../../core/session';
import { attempt } from '../../shared/attempt';
import { Confirm } from '../../shared/confirm';
import { EmptyState } from '../../shared/empty-state';
import { JobRow } from '../../shared/job-row';

@Component({
  selector: 'app-history',
  imports: [Confirm, EmptyState, JobRow, NgIcon, HlmButtonImports, HlmInputImports, HlmNativeSelectImports, HlmSkeletonImports],
  providers: [provideIcons({ lucideDownload, lucideHistory, lucideRotateCcw, lucideTrash2 })],
  host: { class: 'mx-auto flex w-full max-w-5xl flex-col gap-4' },
  templateUrl: './history.html',
})
export class History {
  private readonly api = inject(Api);
  readonly session = inject(Session);

  readonly kinds = KINDS;
  readonly data = signal<HistoryPage | null>(null);
  readonly error = signal('');
  readonly status = signal('');
  readonly kind = signal('');
  readonly query = signal('');
  readonly page = signal(1);
  readonly clearing = signal(false);
  readonly retrying = signal(false);
  readonly pages = computed(() => Math.max(1, Math.ceil((this.data()?.total ?? 0) / (this.data()?.size || 1))));
  readonly filtered = computed(() => !!(this.status() || this.kind() || this.query()));
  private latest = 0;
  private timer?: ReturnType<typeof setTimeout>;

  constructor() {
    const destroy = inject(DestroyRef);
    const live = inject(Live);
    live.on('job', (job: Job) => job.finishedAt && this.later(), destroy);
    live.on('open', () => void this.load(), destroy);
    destroy.onDestroy(() => clearTimeout(this.timer));
    void this.load();
  }

  async load(): Promise<void> {
    const request = ++this.latest;
    try {
      const data = await this.api.history({ status: this.status(), kind: this.kind(), q: this.query(), page: String(this.page()) });
      if (request !== this.latest) return;
      this.data.set(data);
      this.error.set('');
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the history'));
    }
  }

  filter(target: 'status' | 'kind' | 'query', value: string): void {
    this[target].set(value);
    this.page.set(1);
    if (target === 'query') this.later();
    else void this.load();
  }

  go(page: number): void {
    this.page.set(page);
    void this.load();
  }

  requeue = (job: Job) => attempt(() => this.api.requeue(job.id), 'Could not queue that file', 'Queued again');

  async remove(job: Job): Promise<void> {
    if (await attempt(() => this.api.deleteHistory(job.id), 'Could not remove that entry')) await this.load();
  }

  async retryFailed(): Promise<void> {
    this.retrying.set(true);
    await attempt(async () => {
      const { queued } = await this.api.retryFailed();
      if (queued) toast.success(queued === 1 ? '1 file queued again' : `${queued} files queued again`);
      else toast.info('No failed files left to retry');
    }, 'Could not retry those files');
    this.retrying.set(false);
  }

  async clear(): Promise<void> {
    if (await attempt(() => this.api.clearHistory(), 'Could not clear the history', 'History cleared')) {
      this.page.set(1);
      await this.load();
    }
  }

  downloadUrl = (job: Job) => this.api.downloadUrl(job.resultPath);
  value = (event: Event) => (event.target as HTMLInputElement).value;

  /** Gathers a burst of changes into one request. */
  private later(): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.load(), 300);
  }
}
