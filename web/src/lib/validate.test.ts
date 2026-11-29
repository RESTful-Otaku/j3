import { describe, it, expect } from 'vitest';
import { cleanEmail, cleanName, validEmail, clampInt, cleanString } from './validate';

describe('validate', () => {
  it('cleans control + length', () => { expect(cleanName('  A\x00B ')).toBe('AB'); expect(cleanName('x'.repeat(300)).length).toBe(200); });
  it('email canonical + valid', () => { expect(cleanEmail(' A@B.CO ')).toBe('a@b.co'); expect(validEmail('a@b.co')).toBe(true); expect(validEmail('a b@c.d')).toBe(false); expect(validEmail('a@b')).toBe(false); });
  it('clamp', () => { expect(clampInt(99, 0, 10)).toBe(10); expect(clampInt(NaN, 0, 10)).toBe(0); expect(cleanString(' a ', 1)).toBe('a'); });
});
