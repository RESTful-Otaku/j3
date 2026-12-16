// Small shared presentation helpers used by every live view.

export function initials(name: string): string {
  return name
    .replace(/\s*\(.*\)$/, '')
    .split(' ')
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0] ?? '')
    .join('')
    .toUpperCase();
}

// Technical DQs are stored as dq_<loser> ("red was disqualified"), so a
// naive `outcome === 'win_red'` check names the wrong winner for them.
export function winnerCorner(outcome: string | null | undefined): 'red' | 'blue' | '' {
  switch (outcome) {
    case 'win_red':
    case 'dq_blue':
      return 'red';
    case 'win_blue':
    case 'dq_red':
      return 'blue';
    default:
      return '';
  }
}

export function isDisqualification(outcome: string | null | undefined): boolean {
  return outcome === 'dq_red' || outcome === 'dq_blue';
}

export function clockText(seconds: number): string {
  const safe = Math.max(0, Math.floor(seconds));
  return `${String(Math.floor(safe / 60)).padStart(2, '0')}:${String(safe % 60).padStart(2, '0')}`;
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
