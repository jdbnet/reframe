import { Component, computed, input } from '@angular/core';
import { Status } from '../core/types';

const STYLES: Record<Status, { label: string; tone: string }> = {
  pending: { label: 'Waiting', tone: 'text-muted-foreground bg-muted' },
  processing: { label: 'Running', tone: 'text-primary bg-primary/12' },
  success: { label: 'Done', tone: 'text-success bg-success/12' },
  skipped: { label: 'Skipped', tone: 'text-warning bg-warning/12' },
  failed: { label: 'Failed', tone: 'text-danger bg-danger/12' },
  cancelled: { label: 'Cancelled', tone: 'text-muted-foreground bg-muted' },
};

@Component({
  selector: 'app-status',
  template: `<span class="inline-flex h-5 items-center rounded-full px-2 text-xs font-medium" [class]="style().tone">{{ style().label }}</span>`,
})
export class StatusBadge {
  readonly status = input.required<Status>();
  readonly style = computed(() => STYLES[this.status()]);
}
