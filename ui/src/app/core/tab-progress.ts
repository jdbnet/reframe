import { DestroyRef, inject } from '@angular/core';
import { Live } from './live';
import { Job } from './types';

const PREFIX = /^\d+% · /;

/** Puts how far along the running jobs are in the tab's title, to watch from another tab. */
export function showProgressInTab(): void {
  const live = inject(Live);
  const destroy = inject(DestroyRef);
  const running = new Map<number, number>();

  const show = () => {
    const values = [...running.values()];
    const prefix = values.length ? `${Math.round(values.reduce((a, b) => a + b, 0) / values.length)}% · ` : '';
    document.title = prefix + document.title.replace(PREFIX, '');
  };

  live.on(
    'progress',
    ({ id, progress }: { id: number; progress: number }) => {
      running.set(id, progress);
      show();
    },
    destroy,
  );
  live.on(
    'job',
    (job: Job) => {
      if (job.status === 'processing') return;
      if (running.delete(job.id)) show();
    },
    destroy,
  );
  // Whatever finished while the connection was down will not be heard about.
  live.on(
    'open',
    () => {
      running.clear();
      show();
    },
    destroy,
  );
  destroy.onDestroy(() => (document.title = document.title.replace(PREFIX, '')));
}
