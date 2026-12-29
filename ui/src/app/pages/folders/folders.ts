import { Component, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideFolderSync, lucidePencil, lucidePlus, lucideScanSearch, lucideTrash2 } from '@ng-icons/lucide';
import { HlmBadgeImports } from '@spartan-ng/helm/badge';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmSkeletonImports } from '@spartan-ng/helm/skeleton';
import { HlmSwitchImports } from '@spartan-ng/helm/switch';
import { toast } from '@spartan-ng/brain/sonner';
import { Api, Folder, errorMessage } from '../../core/api';
import { KINDS, matching, recipesFor } from '../../core/profile';
import { Preset } from '../../core/types';
import { baseName } from '../../core/format';
import { attempt } from '../../shared/attempt';
import { Confirm } from '../../shared/confirm';
import { EmptyState } from '../../shared/empty-state';

@Component({
  selector: 'app-folders',
  imports: [Confirm, EmptyState, NgIcon, RouterLink, HlmBadgeImports, HlmButtonImports, HlmSkeletonImports, HlmSwitchImports],
  providers: [provideIcons({ lucideFolderSync, lucidePencil, lucidePlus, lucideScanSearch, lucideTrash2 })],
  host: { class: 'flex flex-col gap-4' },
  template: `
    @if (error()) {
      <p class="text-danger text-sm" role="alert">{{ error() }}</p>
    }
    @if (folders(); as list) {
      @if (list.length) {
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="text-muted-foreground text-sm">New files are converted once they have stopped changing for a couple of minutes.</p>
          <a hlmBtn routerLink="/folders/new"><ng-icon name="lucidePlus" aria-hidden="true" />Add folder</a>
        </div>
        <ul class="flex flex-col gap-2">
          @for (folder of list; track folder.id) {
            <li class="bg-card flex flex-wrap items-center gap-3 rounded-lg border p-3">
              <hlm-switch [checked]="folder.enabled" (checkedChange)="enable(folder, $event)" [aria-label]="'Watch ' + folder.path" />
              <div class="min-w-0 flex-1 basis-52">
                <p class="flex items-center gap-2 text-sm font-medium">
                  <span class="truncate">{{ name(folder.path) }}</span>
                  @if (!folder.enabled) {
                    <span hlmBadge variant="secondary">Paused</span>
                  }
                </p>
                <p class="text-muted-foreground truncate font-mono text-xs" [title]="folder.path">{{ folder.path }}</p>
                <p class="mt-1 text-xs">{{ choices(folder) }}</p>
                <p class="text-muted-foreground truncate text-xs" [title]="folder.outputDir">{{ target(folder) }}</p>
              </div>
              <div class="ms-auto flex items-center gap-1">
                <button hlmBtn variant="ghost" size="sm" type="button" [disabled]="!folder.enabled || scanning() === folder.id" (click)="scan(folder)">
                  <ng-icon name="lucideScanSearch" aria-hidden="true" />{{ scanning() === folder.id ? 'Scanning…' : 'Scan now' }}
                </button>
                <a hlmBtn variant="ghost" size="icon-sm" [routerLink]="['/folders', folder.id]" aria-label="Edit" title="Edit"><ng-icon name="lucidePencil" /></a>
                <button hlmBtn variant="ghost" size="icon-sm" type="button" aria-label="Remove" title="Remove" (click)="ask(folder)"><ng-icon name="lucideTrash2" /></button>
              </div>
            </li>
          }
        </ul>
      } @else {
        <app-empty icon="lucideFolderSync" title="No watch folders" description="Add a folder and new files in it are converted automatically.">
          <a hlmBtn routerLink="/folders/new">Add folder</a>
        </app-empty>
      }
    } @else if (!error()) {
      <hlm-skeleton class="h-24 w-full" />
    }
    <app-confirm [(open)]="removing" title="Remove watch folder?" [description]="'Reframe stops watching ' + (doomed()?.path ?? '') + '. Your files are not touched.'" action="Remove" (confirmed)="remove()" />
  `,
})
export class Folders {
  private readonly api = inject(Api);

  readonly folders = signal<Folder[] | null>(null);
  readonly error = signal('');
  readonly presets = signal<Preset[]>([]);
  readonly scanning = signal(0);
  readonly removing = signal(false);
  readonly doomed = signal<Folder | null>(null);

  constructor() {
    void this.load();
    // Only names the choices in each summary, so failing is harmless.
    this.api.presets().then(
      (list) => this.presets.set(list),
      () => undefined,
    );
  }

  async load(): Promise<void> {
    try {
      this.folders.set(await this.api.folders());
      this.error.set('');
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the watch folders'));
    }
  }

  readonly name = baseName;

  choices(folder: Folder): string {
    const recipes = recipesFor(this.presets());
    return KINDS.filter((k) => folder.profile[k.kind].enabled)
      .map((k) => `${k.label}: ${matching(recipes[k.kind], k.kind, folder.profile)?.name ?? 'own settings'}`)
      .join(' · ');
  }

  target(folder: Folder): string {
    return folder.outputMode === 'overwrite' ? 'Replaces the originals' : `Saves to ${folder.outputDir}`;
  }

  async enable(folder: Folder, enabled: boolean): Promise<void> {
    await attempt(() => this.api.enableFolder(folder.id, enabled), 'Could not change that folder');
    await this.load();
  }

  async scan(folder: Folder): Promise<void> {
    this.scanning.set(folder.id);
    await attempt(async () => {
      const { queued, waiting } = await this.api.scanFolder(folder.id, false);
      const still = waiting ? `, ${waiting} changed too recently to queue yet` : '';
      toast.success(queued ? `${queued} queued${still}` : `Nothing new to convert${still}`);
    }, 'Could not scan that folder');
    this.scanning.set(0);
  }

  ask(folder: Folder): void {
    this.doomed.set(folder);
    this.removing.set(true);
  }

  async remove(): Promise<void> {
    if (await attempt(() => this.api.deleteFolder(this.doomed()!.id), 'Could not remove that folder', 'Folder removed')) await this.load();
  }
}
