import { Component, inject, signal } from '@angular/core';
import { FormField, FormRoot, form, required, submit } from '@angular/forms/signals';
import { ActivatedRoute, Router } from '@angular/router';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideEye, lucideEyeOff } from '@ng-icons/lucide';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmFieldImports } from '@spartan-ng/helm/field';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmInputGroupImports } from '@spartan-ng/helm/input-group';
import { errorMessage } from '../../core/api';
import { safeRedirect } from '../../core/redirect';
import { Session } from '../../core/session';
import { AuthLayout } from '../../shared/auth-layout';

@Component({
  selector: 'app-login',
  imports: [AuthLayout, FormField, FormRoot, HlmButtonImports, HlmFieldImports, HlmInputImports, HlmInputGroupImports, NgIcon],
  providers: [provideIcons({ lucideEye, lucideEyeOff })],
  templateUrl: './login.html',
})
export class Login {
  private readonly session = inject(Session);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  readonly model = signal({ username: '', password: '' });
  readonly loginForm = form(this.model, (path) => {
    required(path.username, { message: 'Username is required.' });
    required(path.password, { message: 'Password is required.' });
  });
  readonly error = signal('');
  readonly showPassword = signal(false);
  readonly busy = signal(false);

  constructor() {
    void this.prepare();
  }

  async onSubmit(event: Event): Promise<void> {
    event.preventDefault();
    this.error.set('');
    await submit(this.loginForm, async () => {
      this.busy.set(true);
      try {
        await this.session.login(this.model().username, this.model().password);
        await this.leave();
      } catch (err) {
        this.error.set(errorMessage(err, 'Invalid username or password'));
      } finally {
        this.busy.set(false);
      }
    });
  }

  private async prepare(): Promise<void> {
    try {
      await this.session.ensure();
      if (this.session.authenticated()) await this.leave();
    } catch {
      this.error.set('Cannot reach the server.');
    }
  }

  private leave(): Promise<boolean> {
    return this.router.navigateByUrl(safeRedirect(this.route.snapshot.queryParamMap.get('redirect')));
  }
}
