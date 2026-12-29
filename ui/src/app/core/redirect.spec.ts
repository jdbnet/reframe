import { safeRedirect } from './redirect';

describe('safeRedirect', () => {
  it('keeps local paths', () => expect(safeRedirect('/settings?a=1')).toBe('/settings?a=1'));

  it('refuses anything that leaves the site', () => {
    for (const path of [null, '', 'https://example.com', '//example.com', '/\\example.com']) {
      expect(safeRedirect(path)).toBe('/');
    }
  });
});
