import { Component, DestroyRef, computed, inject, linkedSignal, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideArrowUpToLine, lucideClock, lucideListVideo, lucidePause, lucidePlay, lucideRotateCcw, lucideX } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmCheckboxImports } from '@spartan-ng/helm/checkbox';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmPopoverImports } from '@spartan-ng/helm/popover';
import { HlmSkeletonImports } from '@spartan-ng/helm/skeleton';
import { Api, Job, QueueSettings, QueueState, errorMessage } from '../../core/api';
import { baseName } from '../../core/format';
import { Live } from '../../core/live';
import { attempt } from '../../shared/attempt';
import { Confirm } from '../../shared/confirm';
import { EmptyState } from '../../shared/empty-state';
import { JobRow } from '../../shared/job-row';

@Component({
  selector: 'app-queue',
  imports: [Confirm, EmptyState, JobRow, NgIcon, RouterLink, HlmButtonImports, HlmCheckboxImports, HlmInputImports, HlmPopoverImports, HlmSkeletonImports],
  providers: [provideIcons({ lucideArrowUpToLine, lucideClock, lucideListVideo, lucidePause, lucidePlay, lucideRotateCcw, lucideX })],
  host: { class: 'mx-auto flex w-full max-w-5xl flex-col gap-6' },
  templateUrl: './queue.html',
})
export class Queue {
  private readonly api = inject(Api);

  readonly state = signal<QueueState | null>(null);
  readonly recent = signal<Job[]>([]);
  readonly error = signal('');
  readonly clearing = signal(false);
  readonly saving = signal(false);
  private readonly picked = signal<ReadonlySet<number>>(new Set());
  readonly running = computed(() => this.state()?.jobs.filter((job) => job.status === 'processing') ?? []);
  readonly waiting = computed(() => this.state()?.jobs.filter((job) => job.status === 'pending') ?? []);
  /** The ticked jobs that are still waiting. */
  readonly selected = computed(() => this.waiting().filter((job) => this.picked().has(job.id)).map((job) => job.id));
  readonly allSelected = computed(() => !!this.waiting().length && this.selected().length === this.waiting().length);
  private timer?: ReturnType<typeof setTimeout>;
  readonly start = linkedSignal(() => this.state()?.queue.windowStart ?? '');
  readonly end = linkedSignal(() => this.state()?.queue.windowEnd ?? '');
  readonly windowChanged = computed(() => {
    const queue = this.state()?.queue;
    return !!queue && (this.start() !== queue.windowStart || this.end() !== queue.windowEnd);
  });
  readonly headline = computed(() => {
    const s = this.state();
    if (!s) return '';
    if (s.reason === 'paused') return 'Paused';
    if (s.reason === 'outside_window' && !s.processing) return `Waiting until ${s.queue.windowStart}`;
    if (s.processing) return `Converting ${s.processing} ${s.processing === 1 ? 'file' : 'files'}`;
    return s.pending ? 'Starting' : 'Idle';
  });
  readonly subline = computed(() => {
    const s = this.state();
    if (!s) return '';
    const waiting = s.pending ? `${s.pending} waiting` : 'Nothing waiting';
    return s.reason === 'paused' && s.processing ? `${s.processing} finishing, ${waiting.toLowerCase()}` : waiting;
  });

  constructor() {
    const live = inject(Live);
    const destroy = inject(DestroyRef);
    live.on('queue', () => this.later(), destroy);
    live.on('open', () => void this.load(), destroy);
    live.on('job', () => this.later(), destroy);
    destroy.onDestroy(() => clearTimeout(this.timer));
    live.on(
      'progress',
      ({ id, progress }: { id: number; progress: number }) =>
        this.state.update((s) => s && { ...s, jobs: s.jobs.map((job) => (job.id === id ? { ...job, progress } : job)) }),
      destroy,
    );
    void this.load();
  }

  async load(): Promise<void> {
    try {
      const [state, history] = await Promise.all([this.api.queue(), this.api.history({ page: '1' })]);
      this.state.set(state);
      this.recent.set(history.jobs.slice(0, 6));
      this.error.set('');
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the queue'));
    }
  }

  /** Gathers a burst of changes into one request, without waiting for the burst to end. */
  private later(): void {
    this.timer ??= setTimeout(() => {
      this.timer = undefined;
      void this.load();
    }, 500);
  }

  select(id: number, on: boolean): void {
    this.picked.update((current) => {
      const next = new Set(current);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  selectAll(on: boolean): void {
    this.picked.set(new Set(on ? this.waiting().map((job) => job.id) : []));
  }

  async bulk(action: 'cancel' | 'bump'): Promise<void> {
    const ids = this.selected();
    this.picked.set(new Set());
    await this.act(() => this.api.bulk(ids, action), 'Could not change those jobs', action === 'cancel' ? 'Removed from the queue' : 'Moved to the front');
  }

  async togglePause(): Promise<void> {
    const queue = this.state()!.queue;
    await this.save({ ...queue, paused: !queue.paused }, queue.paused ? 'Queue resumed' : 'Queue paused');
  }

  async saveWindow(): Promise<void> {
    await this.save({ ...this.state()!.queue, windowStart: this.start(), windowEnd: this.end() }, 'Schedule saved');
  }

  cancel = (job: Job) => this.act(() => this.api.cancel(job.id), 'Could not cancel that job');
  bump = (job: Job) => this.act(() => this.api.bump(job.id), 'Could not move that job', 'Moved to the front');
  requeue = (job: Job) => this.act(() => this.api.requeue(job.id), 'Could not queue that file', 'Queued again');
  clear = () => this.act(() => this.api.clearQueue(), 'Could not clear the queue', 'Waiting jobs removed');

  name = (job: Job) => baseName(job.sourcePath);
  value = (event: Event) => (event.target as HTMLInputElement).value;

  private async save(queue: QueueSettings, message: string): Promise<void> {
    this.saving.set(true);
    await this.act(() => this.api.saveQueue(queue), 'Could not change the queue', message);
    this.saving.set(false);
  }

  private async act(action: () => Promise<unknown>, failure: string, success = ''): Promise<void> {
    if (await attempt(action, failure, success)) await this.load();
  }
}
