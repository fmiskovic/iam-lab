// One-time codes (RFC 6238) the way an authenticator app computes them, with Keycloak's
// default OTP policy: HMAC-SHA1, 6 digits, 30 seconds.
import { createHmac } from 'node:crypto';
import { setTimeout as sleep } from 'node:timers/promises';

const BASE32 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

/** Decodes the key Keycloak shows under "Unable to scan?" (base32, in groups of four). */
export function base32Decode(text) {
  const clean = text.replace(/[\s=]/g, '').toUpperCase();
  const bytes = [];
  let value = 0;
  let bits = 0;
  for (const char of clean) {
    const index = BASE32.indexOf(char);
    if (index < 0) throw new Error(`not a base32 character: ${JSON.stringify(char)}`);
    value = ((value << 5) | index) & 0xffff;
    bits += 5;
    if (bits >= 8) {
      bytes.push((value >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }
  return Buffer.from(bytes);
}

/** The code for a key at a time (milliseconds), and the 30-second step it belongs to. */
export function totp(key, { time = Date.now(), period = 30, digits = 6 } = {}) {
  const step = Math.floor(time / 1000 / period);
  const message = Buffer.alloc(8);
  message.writeBigUInt64BE(BigInt(step));
  const mac = createHmac('sha1', key).update(message).digest();
  const offset = mac[mac.length - 1] & 0x0f;
  const code = (mac.readUInt32BE(offset) & 0x7fffffff) % 10 ** digits;
  return { code: String(code).padStart(digits, '0'), step };
}

/** An authenticator app with one account. Keycloak rejects a code it already accepted, so the
 * app waits for the next 30-second step before it hands out a code a second time. */
export class AuthenticatorApp {
  #key;
  #now;
  #lastStep = -1;

  constructor(base32Key, { now = Date.now } = {}) {
    this.#key = base32Decode(base32Key);
    if (this.#key.length === 0) throw new Error('empty OTP key');
    this.#now = now;
  }

  async nextCode() {
    for (;;) {
      const { code, step } = totp(this.#key, { time: this.#now() });
      if (step > this.#lastStep) {
        this.#lastStep = step;
        return code;
      }
      await sleep(500);
    }
  }
}
