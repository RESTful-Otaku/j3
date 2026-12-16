import { describe, expect, it } from 'vitest';
import { isDisqualification, winnerCorner } from './format';

describe('winnerCorner', () => {
  it('maps plain wins', () => {
    expect(winnerCorner('win_red')).toBe('red');
    expect(winnerCorner('win_blue')).toBe('blue');
  });
  it('reads dq_<loser> as the opponent winning', () => {
    expect(winnerCorner('dq_red')).toBe('blue');
    expect(winnerCorner('dq_blue')).toBe('red');
    expect(isDisqualification('dq_red')).toBe(true);
  });
  it('has no winner for a draw or an empty result', () => {
    expect(winnerCorner('draw')).toBe('');
    expect(winnerCorner('')).toBe('');
    expect(winnerCorner(null)).toBe('');
  });
});
