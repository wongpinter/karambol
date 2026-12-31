const NAME_KEY = 'karambol.name';
const TOKEN_KEY = 'karambol.token';
const ROOM_KEY = 'karambol.room';
const MUTED_KEY = 'karambol.muted';

function read(storage: Storage, key: string): string {
  try {
    return storage.getItem(key) ?? '';
  } catch {
    return '';
  }
}

function write(storage: Storage, key: string, value: string): void {
  try {
    if (value) storage.setItem(key, value);
    else storage.removeItem(key);
  } catch {
    // Storage can be unavailable in private or embedded contexts.
  }
}

/** Display name survives reloads and is shared across tabs. */
export function loadName(): string {
  try {
    return window.localStorage.getItem(NAME_KEY) ?? '';
  } catch {
    return '';
  }
}

export function saveName(name: string): void {
  try {
    write(window.localStorage, NAME_KEY, name);
  } catch {
    // ignore
  }
}

/**
 * Per-tab reconnection token. sessionStorage keeps a refresh on the same seat
 * without letting a second tab steal the connection from the first. The server
 * validates its alphabet and length. Legacy localStorage tokens are migrated.
 */
export function loadToken(): string {
  let token = '';
  try {
    token = read(window.sessionStorage, TOKEN_KEY) || read(window.localStorage, TOKEN_KEY);
  } catch {
    token = '';
  }
  if (!isValidToken(token)) {
    token = createToken();
  }
  try {
    write(window.sessionStorage, TOKEN_KEY, token);
    write(window.localStorage, TOKEN_KEY, '');
  } catch {
    // ignore
  }
  return token;
}

export function saveToken(token: string): void {
  if (!isValidToken(token)) return;
  try {
    write(window.sessionStorage, TOKEN_KEY, token);
  } catch {
    // ignore
  }
}

/** The room code is kept per-tab so a refresh reclaims the same seat. */
export function loadRoomCode(): string {
  let code = '';
  try {
    code = read(window.sessionStorage, ROOM_KEY);
  } catch {
    code = '';
  }
  code = code.toUpperCase();
  return /^[A-Z0-9]{4}$/.test(code) ? code : '';
}

export function saveRoomCode(code: string): void {
  try {
    write(window.sessionStorage, ROOM_KEY, code.toUpperCase());
  } catch {
    // ignore
  }
}

export function clearRoomCode(): void {
  try {
    write(window.sessionStorage, ROOM_KEY, '');
  } catch {
    // ignore
  }
}

export function loadMuted(): boolean {
  try {
    return window.localStorage.getItem(MUTED_KEY) === '1';
  } catch {
    return false;
  }
}

export function saveMuted(muted: boolean): void {
  try {
    write(window.localStorage, MUTED_KEY, muted ? '1' : '');
  } catch {
    // ignore
  }
}

function isValidToken(token: string): boolean {
  return /^[A-Za-z0-9_-]{16,96}$/.test(token);
}

function createToken(): string {
  const bytes = new Uint8Array(24);
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < bytes.length; i++) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }
  let out = '';
  for (const b of bytes) out += b.toString(16).padStart(2, '0');
  return out;
}
