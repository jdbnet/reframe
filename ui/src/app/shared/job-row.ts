import { Component, computed, input } from '@angular/core';
import { HlmProgressImports } from '@spartan-ng/helm/progress';
import { Job } from '../core/types';
import { baseName, bytes, change, duration, when } from '../core/format';
import { StatusBadge } from './status-badge';

/** One job: what it is, how it is going and, on request, the details. Actions are projected. */
@Component({
  selector: 'app-job-row',
  imports: [HlmProgressImports, StatusBadge],
  host: { class: 'bg-card block rounded-lg border p-3' },
  template: `
    <div class="flex flex-wrap items-start gap-x-3 gap-y-2">
      <div class="min-w-0 flex-1 basis-60">
        <div class="flex items-center gap-2">
          <app-status [status]="job().status" />
          <p class="truncate text-sm font-medium" [title]="job().sourcePath">{{ name() }}</p>
        </div>
        <p class="text-muted-foreground mt-1 text-xs">{{ summary() }}</p>
        @if (job().error) {
          <p class="text-danger mt-1 text-xs break-words">{{ job().error }}</p>
        }
      </div>
      <div class="ms-auto flex items-center gap-1"><ng-content /></div>
    </div>
    @if (job().status === 'processing') {
      <div class="mt-2 flex items-center gap-2">
        <hlm-progress class="flex-1" [value]="percent()" [attr.aria-label]="'Progress of ' + name()">
          <hlm-progress-indicator />
        </hlm-progress>
        <span class="text-muted-foreground w-10 text-right text-xs tabular-nums">{{ percent() }}%</span>
      </div>
    }
    <details class="mt-2 text-xs">
      <summary class="text-muted-foreground hover:text-foreground w-fit cursor-pointer select-none">Details</summary>
      <dl class="mt-2 grid gap-x-3 gap-y-1 sm:grid-cols-[7rem_1fr]">
        <dt class="text-muted-foreground">From</dt>
        <dd class="font-mono break-all">{{ job().sourcePath }}</dd>
        <dt class="text-muted-foreground">To</dt>
        <dd class="font-mono break-all">{{ job().resultPath || job().outputPath }}</dd>
        @if (job().command) {
          <dt class="text-muted-foreground">ffmpeg command</dt>
          <dd class="font-mono break-all">{{ job().command }}</dd>
        }
      </dl>
    </details>
  `,
})
export class JobRow {
  readonly job = input.required<Job>();
  readonly name = computed(() => baseName(this.job().sourcePath));
  readonly percent = computed(() => Math.min(100, Math.max(0, Math.round(this.job().progress))));
  readonly summary = computed(() => {
    const job = this.job();
    const took = job.finishedAt && job.startedAt ? duration((job.finishedAt - job.startedAt) / 1000) : '';
    return [bytes(job.originalSize), change(job), took, job.detail, when(job.finishedAt)].filter(Boolean).join(' · ');
  });
}
