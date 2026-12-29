import { Component, inject, input, model, signal } from '@angular/core';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideFolderOpen } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmDialogImports } from '@spartan-ng/helm/dialog';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { Api } from '../core/api';
import { Session } from '../core/session';
import { FolderBrowser } from './folder-browser';

/** A folder path: typed, browsed to, or on the desktop picked with the system chooser. */
@Component({
  selector: 'app-path-field',
  imports: [FolderBrowser, NgIcon, HlmButtonImports, HlmDialogImports, HlmInputImports],
  providers: [provideIcons({ lucideFolderOpen })],
  template: `
    <div class="flex gap-2">
      <input hlmInput class="min-w-0 flex-1 font-mono text-xs" [id]="inputId()" [value]="value()" (input)="value.set($any($event.target).value)" placeholder="/path/to/folder" autocomplete="off" spellcheck="false" />
      <button hlmBtn variant="outline" type="button" (click)="browse()"><ng-icon name="lucideFolderOpen" aria-hidden="true" />Browse</button>
    </div>
    <hlm-dialog [state]="open() ? 'open' : 'closed'" (closed)="open.set(false)">
      <hlm-dialog-content *hlmDialogPortal class="sm:max-w-lg">
        <hlm-dialog-header>
          <h2 hlmDialogTitle>Choose a folder</h2>
          <p hlmDialogDescription>Open the folder you want, then use it.</p>
        </hlm-dialog-header>
        <app-folder-browser [(value)]="browsing" />
        <hlm-dialog-footer>
          <button hlmBtn variant="outline" type="button" (click)="open.set(false)">Cancel</button>
          <button hlmBtn type="button" [disabled]="!browsing()" (click)="use()">Use this folder</button>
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
  readonly browsing = signal('');

  async browse(): Promise<void> {
    if (this.session.desktop()) {
      const { path } = await this.api.pick(true);
      if (path) this.value.set(path);
      return;
    }
    this.browsing.set(this.value());
    this.open.set(true);
  }

  use(): void {
    this.value.set(this.browsing());
    this.open.set(false);
  }
}
