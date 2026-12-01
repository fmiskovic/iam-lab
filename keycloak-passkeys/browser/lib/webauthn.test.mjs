import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { test } from 'node:test';
import { decodeAuthenticatorData, decodeClientData, decodeUserHandle, sha256Hex } from './webauthn.mjs';

function authenticatorData(rpId, flags, signCount) {
  const counter = Buffer.alloc(4);
  counter.writeUInt32BE(signCount);
  return Buffer.concat([createHash('sha256').update(rpId).digest(), Buffer.from([flags]), counter]).toString('base64url');
}

test('decodeAuthenticatorData reads the RP ID hash, the flags and the counter', () => {
  const decoded = decodeAuthenticatorData(authenticatorData('sso.lab', 0x1d, 7)); // UP, UV, BE, BS
  assert.equal(decoded.rpIdHash, sha256Hex('sso.lab'));
  assert.deepEqual(decoded.flags, { UP: 1, UV: 1, BE: 1, BS: 1, AT: 0, ED: 0 });
  assert.equal(decoded.signCount, 7);
});

test('decodeAuthenticatorData shows a missing user verification', () => {
  const decoded = decodeAuthenticatorData(authenticatorData('sso.lab', 0x01, 0)); // UP only
  assert.equal(decoded.flags.UV, 0);
  assert.equal(decoded.flags.UP, 1);
});

test('decodeAuthenticatorData rejects data shorter than 37 bytes', () => {
  assert.throws(() => decodeAuthenticatorData(Buffer.alloc(36).toString('base64url')), /36 bytes/);
});

test('decodeClientData and decodeUserHandle undo base64url', () => {
  const clientData = { type: 'webauthn.get', challenge: 'abc', origin: 'https://sso.lab', crossOrigin: false };
  assert.deepEqual(decodeClientData(Buffer.from(JSON.stringify(clientData)).toString('base64url')), clientData);
  const userId = '4fd0af93-8a83-405e-99ef-0a09d9e538f9';
  assert.equal(decodeUserHandle(Buffer.from(userId, 'utf8').toString('base64url')), userId);
});
