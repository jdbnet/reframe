import { Component, DestroyRef, computed, inject, linkedSignal, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideArrowUpToLine, lucideListVideo, lucidePause, lucidePlay, lucideRotateCcw, lucideX } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmSkeletonImports } from '@spartan-ng/helm/skeleton';
import { Api, Job, QueueSettings, QueueState, errorMessage } from '../../core/api';
import { Live } from '../../core/live';
import { attempt } from '../../shared/attempt';
import { Confirm } from '../../shared/confirm';
import { EmptyState } from '../../shared/empty-state';
import { JobRow } from '../../shared/job-row';

@Component({
  selector: 'app-queue',
  imports: [Confirm, EmptyState, JobRow, NgIcon, RouterLink, HlmButtonImports, HlmInputImports, HlmSkeletonImports],
  providers: [provideIcons({ lucideArrowUpToLine, lucideListVideo, lucidePause, lucidePlay, lucideRotateCcw, lucideX })],
  host: { class: 'flex flex-col gap-6' },
  templateUrl: './queue.html',
})
export class Queue {
  private readonly api = inject(Api);

  readonly state = signal<QueueState | null>(null);
  readonly recent = signal<Job[]>([]);
  readonly error = signal('');
  readonly clearing = signal(false);
  readonly saving = signal(false);
  readonly start = linkedSignal(() => this.state()?.queue.windowStart ?? '');
  readonly end = linkedSignal(() => this.state()?.queue.windowEnd ?? '');
  readonly windowChanged = computed(() => {
    const queue = this.state()?.queue;
    return !!queue && (this.start() !== queue.windowStart || this.end() !== queue.windowEnd);
  });
  readonly statusText = computed(() => {
    const s = this.state();
    if (!s) return '';
    const counts = `${s.processing} running, ${s.pending} waiting`;
    if (s.reason === 'paused') return `Paused. ${counts}.`;
    if (s.reason === 'outside_window') return `Waiting until ${s.queue.windowStart}. ${counts}.`;
    return `${counts}.`;
  });

  constructor() {
    const live = inject(Live);
    const destroy = inject(DestroyRef);
    live.on('queue', () => void this.load(), destroy);
    live.on('open', () => void this.load(), destroy);
    live.on('job', () => void this.load(), destroy);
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
      this.recent.set(history.jobs.slice(0, 5));
      this.error.set('');
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the queue'));
    }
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
