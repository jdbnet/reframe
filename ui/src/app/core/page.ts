import { Injectable, signal } from '@angular/core';

/** Detail pages set this to the record name shown after the section in the shell header. */
@Injectable({ providedIn: 'root' })
export class PageTitle {
  readonly detail = signal('');
}
