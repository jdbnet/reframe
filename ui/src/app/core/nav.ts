import { lucideChartColumn, lucideFolderSync, lucideHistory, lucideListVideo, lucideScrollText, lucideSettings, lucideWandSparkles } from '@ng-icons/lucide';

export interface NavItem {
  to: string;
  label: string;
  icon: string;
  /** Highlight only on this exact path, not the paths below it. */
  exact: boolean;
  /** Sidebar heading. Groups appear in the order they are first used. */
  group: string;
}

export const NAV: NavItem[] = [
  { to: '/', label: 'Queue', icon: 'lucideListVideo', exact: true, group: 'Work' },
  { to: '/convert', label: 'Convert', icon: 'lucideWandSparkles', exact: false, group: 'Work' },
  { to: '/folders', label: 'Watch folders', icon: 'lucideFolderSync', exact: false, group: 'Work' },
  { to: '/history', label: 'History', icon: 'lucideHistory', exact: false, group: 'Records' },
  { to: '/reports', label: 'Reports', icon: 'lucideChartColumn', exact: false, group: 'Records' },
  { to: '/logs', label: 'Logs', icon: 'lucideScrollText', exact: false, group: 'System' },
  { to: '/settings', label: 'Settings', icon: 'lucideSettings', exact: false, group: 'System' },
];

/** Every icon named above must be listed here. */
export const NAV_ICONS = { lucideChartColumn, lucideFolderSync, lucideHistory, lucideListVideo, lucideScrollText, lucideSettings, lucideWandSparkles };
