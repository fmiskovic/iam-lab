// Decodes what the browser posts to Keycloak after navigator.credentials.get(): the client data
// (what the browser saw), the authenticator data (what the authenticator signed) and the user
// handle (which account the passkey belongs to). See https://www.w3.org/TR/webauthn-3/.
import { createHash } from 'node:crypto';

// Authenticator data flags, https://www.w3.org/TR/webauthn-3/#authdata-flags
const FLAGS = [
  ['UP', 0x01], // user present: someone touched or confirmed
  ['UV', 0x04], // user verified: PIN, fingerprint or face
  ['BE', 0x08], // backup eligible: the passkey can be synced
  ['BS', 0x10], // backed up: it is synced
  ['AT', 0x40], // attested credential data follows (registration only)
  ['ED', 0x80], // extension data follows
];

const base64url = (value) => Buffer.from(value, 'base64url');

export function decodeClientData(value) {
  return JSON.parse(base64url(value).toString('utf8'));
}

export function decodeAuthenticatorData(value) {
  const data = base64url(value);
  if (data.length < 37) throw new Error(`authenticator data is ${data.length} bytes, expected at least 37`);
  const flags = Object.fromEntries(FLAGS.map(([name, mask]) => [name, data[32] & mask ? 1 : 0]));
  return { rpIdHash: data.subarray(0, 32).toString('hex'), flags, signCount: data.readUInt32BE(33) };
}

/** Keycloak puts its user ID in the passkey's user handle, as UTF-8. */
export function decodeUserHandle(value) {
  return base64url(value).toString('utf8');
}

export function sha256Hex(text) {
  return createHash('sha256').update(text).digest('hex');
}
