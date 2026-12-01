import assert from 'node:assert/strict';
import { test } from 'node:test';
import { AuthenticatorApp, base32Decode, totp } from './totp.mjs';

// RFC 6238, appendix B: the SHA-1 key is the ASCII string "12345678901234567890".
const RFC_KEY = Buffer.from('12345678901234567890', 'ascii');
const RFC_KEY_BASE32 = 'GEZD GNBV GY3T QOJQ GEZD GNBV GY3T QOJQ';

test('base32Decode reads the key as Keycloak shows it: groups of four, any case', () => {
  assert.deepEqual(base32Decode(RFC_KEY_BASE32), RFC_KEY);
  assert.deepEqual(base32Decode(RFC_KEY_BASE32.toLowerCase()), RFC_KEY);
});

test('base32Decode rejects characters outside the alphabet', () => {
  assert.throws(() => base32Decode('GEZD1'), /not a base32 character/);
});

test('totp matches the RFC 6238 SHA-1 test vectors, last 6 digits', () => {
  const vectors = [
    [59, '287082'],
    [1111111109, '081804'],
    [1111111111, '050471'],
    [1234567890, '005924'],
    [2000000000, '279037'],
  ];
  for (const [seconds, code] of vectors) {
    assert.equal(totp(RFC_KEY, { time: seconds * 1000 }).code, code, `at ${seconds} s`);
  }
});

test('the app does not hand out a code twice in the same 30-second step', async () => {
  let time = 59_000;
  const app = new AuthenticatorApp(RFC_KEY_BASE32, { now: () => time });
  assert.equal(await app.nextCode(), '287082');
  setTimeout(() => {
    time = 89_000; // the next step
  }, 100);
  const second = await app.nextCode();
  assert.equal(second, totp(RFC_KEY, { time: 89_000 }).code);
  assert.notEqual(second, '287082');
});

test('an empty key is rejected', () => {
  assert.throws(() => new AuthenticatorApp(''), /empty OTP key/);
});
