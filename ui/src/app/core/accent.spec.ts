import { applyAccent, isAccent } from './accent';

const property = (name: string) => document.documentElement.style.getPropertyValue(name);

describe('accent', () => {
  it('accepts only #rrggbb', () => {
    expect(isAccent('#1ebe8a')).toBe(true);
    expect(isAccent('#fff')).toBe(false);
    expect(isAccent('red')).toBe(false);
  });

  it('picks a readable foreground and restores the default', () => {
    applyAccent('#ffee00');
    expect(property('--primary')).toBe('#ffee00');
    expect(property('--primary-foreground')).toBe('black');
    applyAccent('#1a237e');
    expect(property('--primary-foreground')).toBe('white');
    applyAccent('');
    expect(property('--primary')).toBe('');
  });
});
