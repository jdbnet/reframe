import { Component, computed, inject, input, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideChevronDown, lucideFilm, lucideImage, lucideMusic } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmProgressImports } from '@spartan-ng/helm/progress';
import { Api } from '../core/api';
import { baseName, bytes, conversion, duration, folderName, percentChange, when } from '../core/format';
import { KINDS } from '../core/profile';
import { Job } from '../core/types';
import { StatusBadge } from './status-badge';

/**
 * One job as a row in a list. Anything marked `select` goes before the picture; everything
 * else projected is treated as the row's actions.
 */
@Component({
  selector: 'app-job-row',
  imports: [NgIcon, HlmButtonImports, HlmProgressImports, StatusBadge],
  providers: [provideIcons({ lucideChevronDown, lucideFilm, lucideImage, lucideMusic })],
  host: { class: 'block px-3 py-2.5' },
  template: `
    <div class="flex items-center gap-3">
      <ng-content select="[select]" />
      <div class="bg-muted text-muted-foreground relative grid aspect-video shrink-0 place-items-center overflow-hidden rounded-md" [class]="large() ? 'w-24 sm:w-36' : 'w-14 sm:w-16'">
        <ng-icon [name]="icon()" [size]="large() ? '1.5rem' : '1rem'" aria-hidden="true" />
        @if (thumbnail(); as src) {
          <img [src]="src" alt="" loading="lazy" decoding="async" class="absolute inset-0 size-full object-cover" (error)="$any($event.target).hidden = true" />
        }
      </div>

      <div class="min-w-0 flex-1">
        <p class="truncate text-sm font-medium" [title]="job().sourcePath">{{ name() }}</p>
        <p class="text-muted-foreground mt-0.5 flex min-w-0 items-center gap-2 text-xs">
          @if (badge()) {
            <app-status [status]="job().status" />
          }
          <span class="line-clamp-2 min-w-0 sm:line-clamp-1">{{ summary() }}</span>
        </p>
        @if (job().status === 'processing') {
          <div class="mt-2 flex items-center gap-3">
            <hlm-progress class="h-2 flex-1" [value]="percent()" [attr.aria-label]="'Progress of ' + name()">
              <hlm-progress-indicator />
            </hlm-progress>
            <span class="w-9 text-right text-xs font-medium tabular-nums">{{ percent() }}%</span>
          </div>
        }
        @if (job().error) {
          <p class="text-danger mt-1 text-xs break-words" [class.line-clamp-2]="!open()">{{ job().error }}</p>
        }
      </div>

      @if (saved()) {
        <span class="shrink-0 text-sm font-semibold tabular-nums" [class]="job().outputSize <= job().originalSize ? 'text-success' : 'text-warning'">{{ saved() }}</span>
      }
      <div class="flex shrink-0 items-center">
        <ng-content />
        <button hlmBtn variant="ghost" size="icon-sm" type="button" [attr.aria-label]="'Details of ' + name()" [attr.aria-expanded]="open()" title="Details" (click)="open.set(!open())">
          <ng-icon name="lucideChevronDown" class="transition-transform" [class.rotate-180]="open()" />
        </button>
      </div>
    </div>

    @if (open()) {
      <dl class="bg-muted/50 mt-2 grid gap-x-3 gap-y-1 rounded-md p-3 text-xs sm:grid-cols-[7rem_1fr]">
        <dt class="text-muted-foreground">From</dt>
        <dd class="font-mono break-all">{{ job().sourcePath }}</dd>
        <dt class="text-muted-foreground">To</dt>
        <dd class="font-mono break-all">{{ job().resultPath || job().outputPath }}</dd>
        @if (job().finishedAt) {
          <dt class="text-muted-foreground">Finished</dt>
          <dd>{{ finished() }}</dd>
        }
        @if (job().command) {
          <dt class="text-muted-foreground">ffmpeg command</dt>
          <dd class="font-mono break-all">{{ job().command }}</dd>
        }
      </dl>
    }
  `,
})
export class JobRow {
  private readonly api = inject(Api);

  readonly job = input.required<Job>();
  /** A bigger picture, for what is being converted now. */
  readonly large = input(false);
  readonly open = signal(false);
  readonly name = computed(() => baseName(this.job().sourcePath));
  readonly icon = computed(() => KINDS.find((k) => k.kind === this.job().kind)!.icon);
  readonly percent = computed(() => Math.min(100, Math.max(0, Math.round(this.job().progress))));
  readonly saved = computed(() => percentChange(this.job()));
  /** Success shows as the saving, and the queue's own headings cover the rest. */
  readonly badge = computed(() => ['skipped', 'failed', 'cancelled'].includes(this.job().status));
  readonly finished = computed(() => when(this.job().finishedAt));
  /** Where the picture comes from: the result once there is one, as overwriting replaces the source. */
  private readonly pictured = computed(() => (this.job().kind === 'audio' ? '' : this.job().resultPath || this.job().sourcePath));
  readonly thumbnail = computed(() => (this.pictured() ? this.api.thumbnailUrl(this.pictured(), this.job().createdAt) : ''));
  readonly summary = computed(() => {
    const job = this.job();
    const type = conversion(job.sourcePath, job.outputPath);
    switch (job.status) {
      case 'processing':
        return [this.timeLeft(), bytes(job.originalSize), type, job.detail].filter(Boolean).join(' · ');
      case 'pending':
        return [bytes(job.originalSize), type, folderName(job.sourcePath)].filter(Boolean).join(' · ');
      case 'success': {
        const took = job.startedAt ? duration((job.finishedAt - job.startedAt) / 1000) : '';
        return [`${bytes(job.originalSize)} → ${bytes(job.outputSize)}`, type, took, job.detail].filter(Boolean).join(' · ');
      }
      default:
        return [bytes(job.originalSize), type, job.detail].filter(Boolean).join(' · ');
    }
  });

  /** A guess from the rate so far, once there is enough to guess from. */
  private timeLeft(): string {
    const { startedAt, progress } = this.job();
    if (!startedAt || progress < 3 || progress >= 100) return 'Starting';
    return `About ${duration((((Date.now() - startedAt) / progress) * (100 - progress)) / 1000)} left`;
  }
}
