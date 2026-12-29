import { Routes } from '@angular/router';
import { authGuard } from './core/auth-guard';

export const routes: Routes = [
  { path: 'login', title: 'Sign in · Reframe', loadComponent: () => import('./pages/login/login').then((m) => m.Login) },
  {
    path: '',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/shell/shell').then((m) => m.Shell),
    // Add pages here, and give each a sidebar entry in core/nav.ts.
    children: [
      { path: '', title: 'Queue · Reframe', loadComponent: () => import('./pages/queue/queue').then((m) => m.Queue) },
      { path: 'convert', title: 'Convert · Reframe', loadComponent: () => import('./pages/convert/convert').then((m) => m.Convert) },
      { path: 'folders', title: 'Watch folders · Reframe', loadComponent: () => import('./pages/folders/folders').then((m) => m.Folders) },
      { path: 'folders/new', title: 'New watch folder · Reframe', loadComponent: () => import('./pages/folders/wizard').then((m) => m.FolderWizard) },
      { path: 'folders/:id', title: 'Watch folder · Reframe', loadComponent: () => import('./pages/folders/folder').then((m) => m.FolderPage) },
      { path: 'history', title: 'History · Reframe', loadComponent: () => import('./pages/history/history').then((m) => m.History) },
      { path: 'reports', title: 'Reports · Reframe', loadComponent: () => import('./pages/reports/reports').then((m) => m.ReportsPage) },
      { path: 'logs', title: 'Logs · Reframe', loadComponent: () => import('./pages/logs/logs').then((m) => m.Logs) },
      { path: 'settings', title: 'Settings · Reframe', loadComponent: () => import('./pages/settings/settings').then((m) => m.Settings) },
    ],
  },
  { path: '**', redirectTo: '' },
];
