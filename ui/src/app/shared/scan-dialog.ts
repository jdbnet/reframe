import { Component, effect, inject, input, model, signal, untracked } from '@angular/core';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmDialogImports } from '@spartan-ng/helm/dialog';
import { HlmSpinnerImports } from '@spartan-ng/helm/spinner';
import { HlmTableImports } from '@spartan-ng/helm/table';
import { Api, Profile, ScanReport, errorMessage } from '../core/api';
import { bytes } from '../core/format';

/** Says what a folder holds and what converting it might save. */
@Component({
  selector: 'app-scan-dialog',
  imports: [HlmButtonImports, HlmDialogImports, HlmSpinnerImports, HlmTableImports],
  template: `
    <hlm-dialog [state]="open() ? 'open' : 'closed'" (stateChanged)="open.set($event === 'open')">
      <hlm-dialog-content *hlmDialogPortal class="max-h-[92dvh] overflow-y-auto sm:max-w-xl">
        <hlm-dialog-header>
          <h2 hlmDialogTitle>Folder scan</h2>
          <p hlmDialogDescription class="break-all">{{ path() }}</p>
        </hlm-dialog-header>

        @if (error()) {
          <p class="text-danger text-sm" role="alert">{{ error() }}</p>
        } @else if (report(); as r) {
          @if (r.files) {
            <dl class="grid grid-cols-3 gap-2 text-center">
              <div class="bg-muted rounded-md p-2">
                <dt class="text-muted-foreground text-xs">To convert</dt>
                <dd class="font-medium tabular-nums">{{ r.convert }} of {{ r.files }}</dd>
              </div>
              <div class="bg-muted rounded-md p-2">
                <dt class="text-muted-foreground text-xs">Takes now</dt>
                <dd class="font-medium tabular-nums">{{ size(r.convertSize) }}</dd>
              </div>
              <div class="bg-muted rounded-md p-2">
                <dt class="text-muted-foreground text-xs">Might take</dt>
                <dd class="font-medium tabular-nums">{{ size(r.estimate) }}</dd>
              </div>
            </dl>
            <p class="text-muted-foreground text-xs">
              A rough guess from typical results with these settings. Test encode a file for a better figure.
              @if (r.skip) {
                {{ r.skip }} already match and would be skipped.
              }
              @if (r.unreadable) {
                {{ r.unreadable }} could not be read.
              }
              @if (r.truncated) {
                Only the first {{ r.files }} files were looked at.
              }
            </p>
            <div hlmTableContainer>
              <table hlmTable>
                <thead hlmTHead>
                  <tr hlmTr>
                    <th hlmTh>What is there</th>
                    <th hlmTh class="text-right">Files</th>
                    <th hlmTh class="text-right">Size</th>
                  </tr>
                </thead>
                <tbody hlmTBody>
                  @for (group of r.groups; track group.kind + group.label) {
                    <tr hlmTr>
                      <td hlmTd>{{ group.label }}</td>
                      <td hlmTd class="text-right tabular-nums">{{ group.files }}</td>
                      <td hlmTd class="text-right tabular-nums">{{ size(group.size) }}</td>
                    </tr>
                  }
                </tbody>
              </table>
            </div>
          } @else {
            <p class="text-muted-foreground text-sm">Nothing here matches the types that are switched on.</p>
          }
        } @else {
          <p class="flex items-center gap-2 text-sm" role="status"><hlm-spinner />Looking through the folder…</p>
        }

        <hlm-dialog-footer>
          <button hlmBtn variant="outline" type="button" (click)="open.set(false)">Close</button>
        </hlm-dialog-footer>
      </hlm-dialog-content>
    </hlm-dialog>
  `,
})
export class ScanDialog {
  private readonly api = inject(Api);

  readonly open = model(false);
  readonly path = input.required<string>();
  readonly profile = input.required<Profile>();
  readonly report = signal<ScanReport | null>(null);
  readonly error = signal('');
  readonly size = bytes;
  private run = 0;

  constructor() {
    effect(() => {
      const open = this.open();
      untracked(() => open && void this.scan());
    });
  }

  private async scan(): Promise<void> {
    const run = ++this.run;
    this.report.set(null);
    this.error.set('');
    try {
      const report = await this.api.scanLibrary(this.path(), this.profile());
      if (run === this.run) this.report.set(report);
    } catch (err) {
      if (run === this.run) this.error.set(errorMessage(err, 'Could not scan that folder'));
    }
  }
}
