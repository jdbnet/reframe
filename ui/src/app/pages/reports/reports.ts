import { Component, computed, inject, signal } from '@angular/core';
import { provideIcons } from '@ng-icons/core';
import { lucideChartColumn } from '@ng-icons/lucide';
import { HlmChartImports, HLM_CHART_THEME, hlmChartTooltip } from '@spartan-ng/helm/chart';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { HlmSkeletonImports } from '@spartan-ng/helm/skeleton';
import { HlmTableImports } from '@spartan-ng/helm/table';
import { barY, defineChart } from '@tanstack/charts';
import { scaleBand } from '@tanstack/charts/scales/band';
import { scaleLinear } from '@tanstack/charts/scales/linear';
import { Api, Reports, errorMessage } from '../../core/api';
import { bytes, duration } from '../../core/format';
import { KINDS } from '../../core/profile';
import { EmptyState } from '../../shared/empty-state';

type Day = Reports['days'][number];

const shortDate = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
const label = (date: string) => shortDate.format(new Date(date));

/** One bar per day. A single series, so the card title names it and there is no legend. */
function dailyChart(days: Day[], name: string, value: (day: Day) => number, format: (n: number) => string) {
  return {
    definition: defineChart(
      {
        marks: [barY(days, { x: 'date', y: value, fill: 'var(--chart-1)', radius: { end: 4 }, maxThickness: 24 })],
        scales: {
          x: { scale: () => scaleBand<string>().padding(0.2), axis: { tickLabels: { thin: true }, ticks: { format: label } } },
          y: { scale: () => scaleLinear(), nice: true, grid: true, axis: { ticks: { count: 4, format } } },
        },
        margin: { left: 64 },
        theme: HLM_CHART_THEME,
      },
      {
        focus: 'group-x',
        tooltip: hlmChartTooltip<Day>({
          content: (points) => {
            const day = points[0].datum;
            return { title: label(day.date), rows: [{ label: name, value: format(value(day)), color: 'var(--chart-1)' }] };
          },
        }),
      },
    ),
    height: 240,
    ariaLabel: `${name} per day`,
  };
}

@Component({
  selector: 'app-reports',
  imports: [EmptyState, HlmChartImports, HlmNativeSelectImports, HlmSkeletonImports, HlmTableImports],
  providers: [provideIcons({ lucideChartColumn })],
  host: { class: 'flex flex-col gap-4' },
  templateUrl: './reports.html',
})
export class ReportsPage {
  private readonly api = inject(Api);

  readonly days = signal(30);
  readonly data = signal<Reports | null>(null);
  readonly error = signal('');
  readonly empty = computed(() => {
    const t = this.data()?.totals;
    return !!t && t.success + t.skipped + t.failed + t.cancelled === 0;
  });
  readonly tiles = computed(() => {
    const t = this.data()?.totals;
    if (!t) return [];
    const percent = t.original ? Math.round((t.saved / t.original) * 100) : 0;
    return [
      { label: 'Space saved', value: bytes(t.saved), note: t.original ? `${percent}% of ${bytes(t.original)}` : '' },
      { label: 'Files converted', value: String(t.success), note: `${t.skipped} skipped` },
      { label: 'Failed', value: String(t.failed), note: `${t.cancelled} cancelled` },
      { label: 'Time converting', value: duration(t.seconds), note: t.success ? `${duration(t.seconds / t.success)} a file` : '' },
    ];
  });
  readonly kinds = computed(() => {
    const data = this.data();
    return data ? KINDS.map((k) => ({ ...k, totals: data.kinds[k.kind] })) : [];
  });
  readonly saved = computed(() => dailyChart(this.data()?.days ?? [], 'Space saved', (d) => d.saved, bytes));
  readonly converted = computed(() => dailyChart(this.data()?.days ?? [], 'Files converted', (d) => d.success, (n) => String(n)));
  readonly bytes = bytes;
  private latest = 0;

  constructor() {
    void this.load();
  }

  async load(): Promise<void> {
    const request = ++this.latest;
    try {
      const data = await this.api.reports(this.days());
      if (request !== this.latest) return;
      this.data.set(data);
      this.error.set('');
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the reports'));
    }
  }

  range(days: string): void {
    this.days.set(Number(days));
    void this.load();
  }
}
