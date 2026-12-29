import { Component, OnInit, inject, model, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideCornerLeftUp, lucideFolder } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmSkeletonImports } from '@spartan-ng/helm/skeleton';
import { Api, errorMessage } from '../core/api';
import { Listing } from '../core/types';

/** Walks the folders the server may use. The folder being looked at is the value. */
@Component({
  selector: 'app-folder-browser',
  imports: [NgIcon, HlmButtonImports, HlmSkeletonImports],
  providers: [provideIcons({ lucideCornerLeftUp, lucideFolder })],
  host: { class: 'block overflow-hidden rounded-md border' },
  template: `
    <div class="bg-muted/50 flex items-center gap-2 border-b px-2 py-1.5">
      @if (listing()?.path) {
        <button hlmBtn variant="ghost" size="icon-xs" type="button" aria-label="Up one folder" title="Up one folder" (click)="load(listing()?.parent ?? '')"><ng-icon name="lucideCornerLeftUp" /></button>
      }
      <p class="min-w-0 flex-1 truncate py-0.5 text-xs" [class.font-mono]="listing()?.path" [title]="listing()?.path ?? ''" aria-live="polite">{{ listing()?.path || 'Starting points' }}</p>
    </div>
    @if (error()) {
      <p class="text-danger p-3 text-sm" role="alert">{{ error() }}</p>
    }
    @if (listing(); as l) {
      <ul class="h-56 overflow-y-auto p-1">
        @if (l.path) {
          @for (entry of l.entries; track entry.path) {
            @if (entry.dir) {
              <li>
                <button hlmBtn variant="ghost" class="w-full justify-start" type="button" (click)="load(entry.path)"><ng-icon name="lucideFolder" class="text-muted-foreground" aria-hidden="true" /><span class="truncate">{{ entry.name }}</span></button>
              </li>
            }
          }
          @if (!hasFolders(l)) {
            <li class="text-muted-foreground p-3 text-sm">No folders inside this one.</li>
          }
        } @else {
          @for (root of l.roots; track root.path) {
            <li>
              <button hlmBtn variant="ghost" class="w-full justify-start" type="button" (click)="load(root.path)">
                <ng-icon name="lucideFolder" class="text-primary" aria-hidden="true" />{{ root.name }}<span class="text-muted-foreground truncate font-mono text-xs">{{ root.path }}</span>
              </button>
            </li>
          }
        }
      </ul>
    } @else if (!error()) {
      <hlm-skeleton class="m-2 h-52" />
    }
  `,
})
export class FolderBrowser implements OnInit {
  private readonly api = inject(Api);

  /** Empty while the starting points are showing. */
  readonly value = model('');
  readonly listing = signal<Listing | null>(null);
  readonly error = signal('');
  private latest = 0;

  ngOnInit(): void {
    void this.load(this.value());
  }

  hasFolders = (listing: Listing) => listing.entries.some((e) => e.dir);

  async load(path: string): Promise<void> {
    const request = ++this.latest;
    this.error.set('');
    try {
      const listing = await this.api.files(path);
      if (request !== this.latest) return;
      this.listing.set(listing);
      this.value.set(listing.path);
    } catch (err) {
      if (request !== this.latest) return;
      // A path that does not exist falls back to the starting points.
      if (path && !this.listing()) return this.load('');
      this.error.set(errorMessage(err, 'Could not open that folder'));
    }
  }
}
