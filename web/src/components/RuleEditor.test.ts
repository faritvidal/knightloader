import { describe, expect, it } from 'vitest';
import { formatSize, parseSize } from './RuleEditor';

describe('formatSize', () => {
  it('names whole sizes in their own unit, counted in steps of 1024', () => {
    expect(formatSize(700 * 1024 ** 2)).toBe('700 MB');
    expect(formatSize(10 * 1024 ** 3)).toBe('10 GB');
  });

  it('shows a size saved as a round thousand in the steps every size reads in', () => {
    expect(formatSize(10 * 1000 ** 3)).toBe('9.31 GB');
    expect(formatSize(500 * 1000 ** 2)).toBe('476.84 MB');
  });

  it('keeps bytes below a kilobyte and leaves an empty bound empty', () => {
    expect(formatSize(1023)).toBe('1023');
    expect(formatSize(0)).toBe('');
    expect(formatSize(undefined)).toBe('');
  });

  it('reads back what it writes for whole sizes', () => {
    expect(parseSize(formatSize(1536 * 1024 ** 2))).toBe(1536 * 1024 ** 2);
  });
});

describe('parseSize', () => {
  it('counts a typed unit in steps of 1024, as the sizes beside it are shown', () => {
    expect(parseSize('700 MB')).toBe(700 * 1024 ** 2);
    expect(parseSize('1,5 gb')).toBe(1.5 * 1024 ** 3);
    expect(parseSize('2k')).toBe(2048);
  });

  it('reads a binary spelling as the same unit', () => {
    expect(parseSize('700 MiB')).toBe(parseSize('700 MB'));
  });
});
