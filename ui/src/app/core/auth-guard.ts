import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { Session } from './session';

export const authGuard: CanActivateFn = async (_route, state) => {
  const session = inject(Session);
  const router = inject(Router);
  try {
    await session.ensure();
  } catch {
    // Server unreachable: the login page will report it on the next attempt.
  }
  if (session.authenticated()) return true;
  return router.createUrlTree(['/login'], { queryParams: { redirect: state.url } });
};
