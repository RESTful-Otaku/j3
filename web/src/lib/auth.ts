import { api, bootstrapQaSession, clearOutbox, demoSession, postJson, resetAuthCache } from './api';
import { setRole, type Role } from './nav';

export type Session = {
  token: string; email: string; role: string; expiresAt: string; userId?: string;
  mustChangePassword?: boolean;
};

// Dynamic session roles are intentionally typed as the pre-admin guide role
// union: guides and overlays have no admin-specific steps, and an admin follows
// the runner walkthrough. The literal `'admin'` overload keeps the real role
// visible to callers that switch identities explicitly.
type GuideRole = Exclude<Role, 'admin'>;

export function uiRole(role: 'admin'): 'admin';
export function uiRole(role: string): GuideRole;
export function uiRole(role: string): Role {
  switch (role) {
    case 'admin':
      return 'admin';
    case 'tournament_runner':
    case 'runner':
      return 'runner';
    case 'official':
    case 'moderator':
      return 'official';
    case 'club_leader':
      return 'club_leader';
    case 'fighter':
      return 'fighter';
    default:
      return 'spectator';
  }
}

export function landingForRole(role: string): string {
  switch (uiRole(role) as Role) {
    case 'admin':
    case 'runner': return '/admin';
    case 'official': return '/official';
    case 'club_leader': return '/club';
    case 'fighter': return '/public';
    default: return '/public';
  }
}

const KEY = 'j3-session';
const QA_BOOTSTRAP_KEY = 'j3-qa-first-run-v1';

// QA mobile builds ship their own seeded SQLite file and read-only API
// snapshot. On first launch, establish the bundled admin identity so the app
// opens straight into a fully populated tournament without a login ceremony.
// Normal web and production builds never set VITE_QA_AUTOLOGIN.
export async function ensureQaFirstRun(): Promise<Session | null> {
  if (import.meta.env.VITE_QA_AUTOLOGIN !== '1') return null;
  if (typeof window === 'undefined') return null;
  if (localStorage.getItem(QA_BOOTSTRAP_KEY) === '1') return null;
  localStorage.setItem(QA_BOOTSTRAP_KEY, '1');
  if (session()) return null;
  const next = await bootstrapQaSession();
  if (!next) return null;
  setRole(uiRole(next.role));
  window.dispatchEvent(new CustomEvent('j3-session-changed', { detail: next }));
  return next;
}

export function session(): Session | null {
  try {
    const raw = localStorage.getItem(KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Session;
    if (!parsed.token) return null;
    // Older demo sessions had no expiry; the server still validates them.
    if (parsed.expiresAt && Date.parse(parsed.expiresAt) < Date.now()) {
      localStorage.removeItem(KEY);
      resetAuthCache();
      return null;
    }
    return parsed;
  } catch { return null; }
}

export function saveSession(value: Session) {
  localStorage.setItem(KEY, JSON.stringify(value));
  resetAuthCache();
}
export function clearSession() {
  localStorage.removeItem(KEY);
  // A stale role would keep the operator nav (and route guard) alive after
  // sign-out, and queued writes belong to the session being ended.
  setRole('spectator');
  clearOutbox();
  resetAuthCache();
}

// Sign out everywhere on this device: revoke the server session best-effort,
// then clear the local session, role and offline write queue.
export async function signOut(): Promise<void> {
  try { await postJson('/api/v1/auth/logout', {}); } catch { /* offline: local clear still wins */ }
  clearSession();
  if (typeof window !== 'undefined') window.dispatchEvent(new Event('j3-session-changed'));
}

// Local QA only: replace the bearer session with one issued for another seeded
// user. Both the API identity and the UI role guard must change together.
export async function switchDemoUser(userId: string) {
  const next = await demoSession(userId);
  setRole(uiRole(next.role));
  window.dispatchEvent(new CustomEvent('j3-session-changed', { detail: next }));
  return next;
}

// Keep the client-side route guard aligned with the verified session on load.
export function syncRoleFromSession() {
  const current = session();
  if (current) setRole(uiRole(current.role));
}

export type LoginResult = {
  email?: string;
  challengeId?: string;
  mfaRequired?: boolean;
  demoCode?: string;
  provider?: string;
  token?: string;
  role?: string;
  userId?: string;
  expiresAt?: string;
  mustChangePassword?: boolean;
};

export async function login(email: string, provider: string, password?: string): Promise<LoginResult> {
  const result = await postJson<LoginResult>('/api/v1/auth/login', { email, password, provider });
  // When no MFA channel is configured the server returns a session directly;
  // store it here so the login page can continue without a code step.
  if (result.token) {
    saveSession({
      token: result.token, email, role: result.role ?? '', expiresAt: result.expiresAt ?? '',
      userId: result.userId, mustChangePassword: result.mustChangePassword,
    });
    if (result.role) setRole(uiRole(result.role));
  }
  return result;
}

export async function verify(email: string, code: string) {
  const result = await postJson<Session>('/api/v1/auth/verify', { email, code });
  saveSession(result);
  setRole(uiRole(result.role));
  return result;
}

export async function passkey(email: string) {
  // Do not touch the real WebAuthn API until a server-issued challenge and
  // relying-party verification exist: creating a credential with a zero
  // challenge would prompt users for a meaningless passkey.
  return login(email, 'passkey');
}

export async function changePassword(currentPassword: string, newPassword: string) {
  const result = await api.changePassword(currentPassword, newPassword);
  const current = session();
  if (current) saveSession({ ...current, mustChangePassword: result.mustChangePassword });
  return result;
}
