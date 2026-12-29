import { toast } from '@spartan-ng/brain/sonner';
import { errorMessage } from '../core/api';

/** Runs an action and reports the outcome as a toast. Returns false if it failed. */
export async function attempt(action: () => Promise<unknown>, failure: string, success = ''): Promise<boolean> {
  try {
    await action();
    if (success) toast.success(success);
    return true;
  } catch (err) {
    toast.error(errorMessage(err, failure));
    return false;
  }
}
