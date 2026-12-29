import { Component, input } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmEmptyImports } from '@spartan-ng/helm/empty';

/** What to show when there is nothing to list. The icon must be provided by the page using it. */
@Component({
  selector: 'app-empty',
  imports: [NgIcon, HlmEmptyImports],
  host: { class: 'block' },
  template: `
    <div hlmEmpty>
      <div hlmEmptyHeader>
        <div hlmEmptyMedia variant="icon"><ng-icon [name]="icon()" aria-hidden="true" /></div>
        <h2 hlmEmptyTitle>{{ title() }}</h2>
        <p hlmEmptyDescription>{{ description() }}</p>
      </div>
      <ng-content />
    </div>
  `,
})
export class EmptyState {
  readonly icon = input.required<string>();
  readonly title = input.required<string>();
  readonly description = input('');
}
