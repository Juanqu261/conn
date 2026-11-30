/**
 * A UUIDv7 (RFC 9562): 48 bits of Unix milliseconds, then random bits with
 * the version and variant set. Conn records take client-generated v7 IDs so
 * a create can be retried safely.
 */
export function uuidv7(now = Date.now()): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  let time = now;
  for (let i = 5; i >= 0; i--) {
    bytes[i] = time % 256;
    time = Math.floor(time / 256);
  }
  bytes[6] = ((bytes[6] ?? 0) & 0x0f) | 0x70;
  bytes[8] = ((bytes[8] ?? 0) & 0x3f) | 0x80;
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

const GITHUB_LOGIN = /^[A-Za-z0-9][A-Za-z0-9-]{0,38}$/;

/** A GitHub login as typed, without "@" or spaces, or undefined if it cannot be one. */
export function githubLogin(input: string): string | undefined {
  const login = input.trim().replace(/^@/, "");
  return GITHUB_LOGIN.test(login) ? login : undefined;
}
