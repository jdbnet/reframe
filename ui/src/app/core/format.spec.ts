import { baseName, bytes, change, duration } from './format';

describe('format', () => {
  it('formats sizes and times', () => {
    expect(bytes(500)).toBe('500 B');
    expect(bytes(1536)).toBe('1.5 KB');
    expect(bytes(-20 * 1024 * 1024)).toBe('-20 MB');
    expect(duration(3725)).toBe('1h 2m');
    expect(baseName('/media/films/a.mkv')).toBe('a.mkv');
  });

  it('describes the change in size only for successful jobs', () => {
    expect(change({ status: 'success', originalSize: 2048, outputSize: 1024 })).toBe('1.0 KB saved');
    expect(change({ status: 'success', originalSize: 1024, outputSize: 2048 })).toBe('1.0 KB larger');
    expect(change({ status: 'failed', originalSize: 1024, outputSize: 0 })).toBe('');
  });
});
