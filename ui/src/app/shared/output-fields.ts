import { Component, input, model } from '@angular/core';
import { HlmFieldImports } from '@spartan-ng/helm/field';
import { HlmNativeSelectImports } from '@spartan-ng/helm/native-select';
import { OutputMode } from '../core/types';
import { PathField } from './path-field';

/** Where converted files go. */
@Component({
  selector: 'app-output-fields',
  imports: [PathField, HlmFieldImports, HlmNativeSelectImports],
  host: { class: 'flex flex-col gap-3' },
  template: `
    <div hlmField>
      <label hlmFieldLabel [for]="prefix() + 'mode'">Save results</label>
      <hlm-native-select [selectId]="prefix() + 'mode'" [value]="mode()" (valueChange)="mode.set($any($event))">
        <option hlmNativeSelectOption value="directory">In an output folder</option>
        <option hlmNativeSelectOption value="overwrite">Over the originals</option>
      </hlm-native-select>
    </div>
    @if (mode() === 'directory') {
      <div hlmField>
        <label hlmFieldLabel [for]="prefix() + 'dir'">Output folder</label>
        <app-path-field [inputId]="prefix() + 'dir'" [(value)]="dir" />
      </div>
    } @else {
      <p class="text-warning text-sm">Originals are replaced once each new file is complete. This cannot be undone.</p>
    }
  `,
})
export class OutputFields {
  readonly mode = model.required<OutputMode>();
  readonly dir = model.required<string>();
  readonly prefix = input('o');
}
