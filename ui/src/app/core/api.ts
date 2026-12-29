import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import * as t from './types';

export * from './types';

/** Every call to the Go server goes through here. */
@Injectable({ providedIn: 'root' })
export class Api {
  private readonly http = inject(HttpClient);

  private get = <T>(url: string, params?: Record<string, string>) => firstValueFrom(this.http.get<T>(`/api/v1${url}`, { params }));
  private post = <T = unknown>(url: string, body: unknown = {}) => firstValueFrom(this.http.post<T>(`/api/v1${url}`, body));
  private put = <T = unknown>(url: string, body: unknown) => firstValueFrom(this.http.put<T>(`/api/v1${url}`, body));
  private delete = (url: string, params?: Record<string, string>) => firstValueFrom(this.http.delete(`/api/v1${url}`, { params }));

  authStatus = () => this.get<t.AuthStatus>('/auth/status');
  login = (username: string, password: string) => this.post('/auth/login', { username, password });
  logout = () => this.post('/auth/logout');
  appearance = () => this.get<t.AppearanceSettings>('/appearance');
  saveAppearance = (body: t.AppearanceSettings) => this.put<t.AppearanceSettings>('/appearance', body);

  queue = () => this.get<t.QueueState>('/jobs');
  saveQueue = (body: t.QueueSettings) => this.put('/queue', body);
  enqueue = (body: t.EnqueueRequest) => this.post<{ queued: number }>('/jobs', body);
  clearQueue = () => this.delete('/jobs');
  cancel = (id: number) => this.post(`/jobs/${id}/cancel`);
  bump = (id: number) => this.post(`/jobs/${id}/bump`);
  requeue = (id: number) => this.post(`/jobs/${id}/requeue`);
  bulk = (ids: number[], action: 'cancel' | 'bump') => this.post<{ changed: number }>('/jobs/bulk', { ids, action });
  retryFailed = () => this.post<{ queued: number }>('/history/retry-failed');
  presets = () => this.get<t.Preset[]>('/presets');
  savePreset = (name: string, profile: t.Profile) => this.post<t.Preset>('/presets', { name, profile });
  deletePreset = (id: string) => this.delete(`/presets/${id}`);
  hardware = () => this.get<t.Hardware[]>('/hardware');
  startTest = (path: string, profile: t.Profile) => this.post<{ id: string }>('/preview/test', { path, profile });
  getTest = (id: string) => this.get<t.TestConversion>(`/preview/test/${id}`);
  stopTest = (id: string) => this.delete(`/preview/test/${id}`);
  scanLibrary = (path: string, profile: t.Profile) => this.post<t.ScanReport>('/scan-library', { path, profile });
  keys = () => this.get<t.ApiKey[]>('/api-keys');
  createKey = (name: string, role: t.ApiKey['role']) => this.post<{ key: string }>('/api-keys', { name, role });
  deleteKey = (id: string) => this.delete(`/api-keys/${id}`);
  preview = (kind: t.Kind, profile: t.Profile) => this.post<{ command: string }>('/preview', { kind, profile });

  history = (params: Record<string, string>) => this.get<t.HistoryPage>('/history', params);
  clearHistory = () => this.delete('/history');
  deleteHistory = (id: number) => this.delete(`/history/${id}`);
  reports = (days: number) => this.get<t.Reports>('/reports', { days: String(days) });
  logs = () => this.get<t.LogEntry[]>('/logs');

  folders = () => this.get<t.Folder[]>('/folders');
  saveFolder = (body: t.FolderInput, id?: number) => (id ? this.put<t.Folder>(`/folders/${id}`, body) : this.post<t.Folder>('/folders', body));
  deleteFolder = (id: number) => this.delete(`/folders/${id}`);
  enableFolder = (id: number, enabled: boolean) => this.post(`/folders/${id}/enabled`, { enabled });
  scanFolder = (id: number, force: boolean) => this.post<{ queued: number; waiting: number }>(`/folders/${id}/scan?force=${force}`);
  forgetFolder = (id: number) => this.post(`/folders/${id}/forget`);

  files = (path: string) => this.get<t.Listing>('/files', { path });
  deleteFile = (path: string) => this.delete('/files', { path });
  thumbnailUrl = (path: string, modified: number) => `/api/v1/files/thumbnail?path=${encodeURIComponent(path)}&v=${modified}`;
  downloadUrl = (path: string) => `/api/v1/files/download?path=${encodeURIComponent(path)}`;

  settings = () => this.get<t.Settings>('/settings');
  saveEngine = (body: t.EngineSettings) => this.put('/settings/engine', body);
  saveNotifications = (body: t.NotificationUpdate) => this.put('/settings/notifications', body);
  /** Desktop only: opens the system file chooser. */
  pick = (directory: boolean) => this.post<{ path: string }>('/desktop/pick', { directory });

  /** XHR, because fetch cannot report upload progress. */
  upload(files: File[], progress: (percent: number) => void): Promise<{ paths: string[] }> {
    const body = new FormData();
    for (const file of files) body.append('file', file, file.name);
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/api/v1/uploads');
      xhr.responseType = 'json';
      xhr.upload.onprogress = (e) => e.lengthComputable && progress((e.loaded / e.total) * 100);
      xhr.onload = () => (xhr.status === 200 ? resolve(xhr.response) : reject(new Error(xhr.response?.error ?? 'Upload failed')));
      xhr.onerror = () => reject(new Error('Upload failed'));
      xhr.send(body);
    });
  }
}

/** The server's `error` message, or the fallback. */
export function errorMessage(err: unknown, fallback: string): string {
  if (err instanceof HttpErrorResponse && typeof err.error?.error === 'string') return err.error.error;
  return fallback;
}
