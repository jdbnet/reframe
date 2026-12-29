import { Component, inject, input, model, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideCornerLeftUp, lucideFolder, lucideFolderOpen } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmDialogImports } from '@spartan-ng/helm/dialog';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { Api, Listing, errorMessage } from '../core/api';
import { Session } from '../core/session';

/** A folder path: typed, browsed to, or on the desktop picked with the system chooser. */
@Component({
  selector: 'app-path-field',
  imports: [NgIcon, HlmButtonImports, HlmDialogImports, HlmInputImports],
  providers: [provideIcons({ lucideCornerLeftUp, lucideFolder, lucideFolderOpen })],
  template: `
    <div class="flex gap-2">
      <input hlmInput class="min-w-0 flex-1 font-mono text-xs" [id]="inputId()" [value]="value()" (input)="value.set($any($event.target).value)" placeholder="/path/to/folder" autocomplete="off" spellcheck="false" />
      <button hlmBtn variant="outline" type="button" (click)="browse()"><ng-icon name="lucideFolderOpen" aria-hidden="true" />Browse</button>
    </div>
    <hlm-dialog [state]="open() ? 'open' : 'closed'" (closed)="open.set(false)">
      <hlm-dialog-content *hlmDialogPortal class="sm:max-w-lg">
        <hlm-dialog-header>
          <h2 hlmDialogTitle>Choose a folder</h2>
          <p hlmDialogDescription class="text-xs break-all" [class.font-mono]="listing()?.path">{{ listing()?.path || 'Starting points' }}</p>
        </hlm-dialog-header>
        @if (error()) {
          <p class="text-danger text-sm" role="alert">{{ error() }}</p>
        }
        <ul class="max-h-80 overflow-y-auto">
          @if (listing()?.path) {
            <li>
              <button hlmBtn variant="ghost" class="w-full justify-start" type="button" (click)="load(listing()?.parent ?? '')"><ng-icon name="lucideCornerLeftUp" aria-hidden="true" />Up</button>
            </li>
            @for (entry of listing()?.entries; track entry.path) {
              @if (entry.dir) {
                <li>
                  <button hlmBtn variant="ghost" class="w-full justify-start" type="button" (click)="load(entry.path)"><ng-icon name="lucideFolder" aria-hidden="true" /><span class="truncate">{{ entry.name }}</span></button>
                </li>
              }
            }
          } @else {
            @for (root of listing()?.roots; track root.path) {
              <li>
                <button hlmBtn variant="ghost" class="w-full justify-start" type="button" (click)="load(root.path)"><ng-icon name="lucideFolder" aria-hidden="true" />{{ root.name }}<span class="text-muted-foreground truncate font-mono text-xs">{{ root.path }}</span></button>
              </li>
            }
          }
        </ul>
        <hlm-dialog-footer>
          <button hlmBtn variant="outline" type="button" (click)="open.set(false)">Cancel</button>
          <button hlmBtn type="button" [disabled]="!listing()?.path" (click)="use()">Use this folder</button>
        </hlm-dialog-footer>
      </hlm-dialog-content>
    </hlm-dialog>
  `,
})
export class PathField {
  private readonly api = inject(Api);
  private readonly session = inject(Session);

  readonly value = model('');
  readonly inputId = input('');
  readonly open = signal(false);
  readonly listing = signal<Listing | null>(null);
  readonly error = signal('');

  async browse(): Promise<void> {
    if (this.session.desktop()) {
      const { path } = await this.api.pick(true);
      if (path) this.value.set(path);
      return;
    }
    this.open.set(true);
    await this.load(this.value());
  }

  async load(path: string): Promise<void> {
    this.error.set('');
    try {
      this.listing.set(await this.api.files(path));
    } catch (err) {
      // A typed path that does not exist falls back to the starting points.
      if (path && !this.listing()?.path) return this.load('');
      this.error.set(errorMessage(err, 'Could not open that folder'));
    }
  }

  use(): void {
    this.value.set(this.listing()!.path);
    this.open.set(false);
  }
}
