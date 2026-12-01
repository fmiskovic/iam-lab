// Signs Anna and Ben in from the store network and from the internet, with passwords, one-time
// codes, passkeys and an existing session, through two flows: Keycloak's built-in browser flow
// and browser-network (terraform/flows.tf). Every row is checked against README.md; a row that
// differs is marked FAIL and the run exits with status 1.
import { chromium } from 'playwright';
import { Device } from './lib/device.mjs';
import { KeycloakAdmin, jwtPayload } from './lib/keycloak.mjs';
import { REALM, REDIRECT_URI, signIn } from './lib/signin.mjs';
import { decodeAuthenticatorData, decodeClientData, decodeUserHandle, sha256Hex } from './lib/webauthn.mjs';

const RP_ID = 'sso.lab';
const PASSWORDS = { anna: 'anna-password', ben: 'ben-password' };
const CLIENT_SECRET = 'portal-secret';
const FLOW_OF_CLIENT = { 'portal-builtin': 'built-in', portal: 'network' };
const REGISTER_PASSKEY = 'webauthn-register-passwordless';
const SECOND_FACTORS = new Set(['otp', 'webauthn', 'webauthn-passwordless']);
const BORING_DETAILS = new Set([
  'auth_method', 'auth_type', 'response_type', 'response_mode', 'redirect_uri', 'consent', 'code_id', 'remember_me',
]);

const admin = new KeycloakAdmin(process.env.KEYCLOAK_ADMIN_URL ?? 'http://keycloak:8080', REALM);
const browsers = {
  store: await chromium.connect(process.env.STORE_BROWSER ?? 'ws://browser-store:3000/chromium'),
  internet: await chromium.connect(process.env.INTERNET_BROWSER ?? 'ws://browser-internet:3000/chromium'),
};

const bold = (text) => `\x1b[1m${text}\x1b[0m`;
const rows = [];
let failures = 0;
let users;

function section(title) {
  console.log(`\n${bold(`== ${title} ==`)}`);
}

function tableHeader(title) {
  section(title);
  console.log(format('#', 'Flow', 'Network', 'User', 'Signs in with', 'Keycloak asked for', 'Result'));
}

function format(n, flow, network, user, method, asked, result) {
  return `${String(n).padStart(3)}  ${flow.padEnd(9)}${network.padEnd(9)}${user.padEnd(5)} ${method.padEnd(36)}${asked.padEnd(50)}${result}`;
}

function note(text) {
  console.log(`     ${text}`);
}

/** One sign-in, printed as one row and compared with what README.md says. */
async function row(spec, expected) {
  const n = rows.length + 1;
  const started = Date.now();
  const result = await signIn(browsers[spec.network], {
    clientId: spec.client,
    method: spec.method,
    username: spec.user,
    password: PASSWORDS[spec.user],
    device: spec.device,
    otpApp: spec.otpApp,
    headers: spec.headers,
    storageState: spec.storageState,
    userVerified: spec.userVerified,
    kcAction: spec.kcAction,
    keepState: spec.keepState,
  });
  // Redeem right away: a later sign-in in the same session changes the client session the code belongs to.
  const idToken = spec.redeem && result.code ? jwtPayload((await redeem(spec.client, result.code)).id_token) : undefined;
  const record = { n, started, ended: Date.now(), idToken, ...spec, ...result };
  rows.push(record);

  const asked = result.asked.length ? result.asked.join(', ') : 'nothing';
  console.log(format(n, FLOW_OF_CLIENT[spec.client], spec.network, spec.user, spec.label, asked, result.outcome));
  const askedAsExpected = result.asked.join('|') === expected.asked.join('|');
  if (!askedAsExpected || !result.outcome.startsWith(expected.outcome)) {
    failures++;
    note(`FAIL: README.md expects "${expected.asked.join(', ') || 'nothing'}" and "${expected.outcome}"`);
  }
  return record;
}

// Not filtered by user: a denied sign-in's LOGIN_ERROR has no user ID, only the username detail,
// and a failed passkey has neither. CODE_TO_TOKEN and CUSTOM_REQUIRED_ACTION are left out:
// the first is the app redeeming the code, the second repeats UPDATE_CREDENTIAL.
const SHOWN_EVENTS = new Set(['LOGIN', 'LOGIN_ERROR', 'UPDATE_CREDENTIAL', 'UPDATE_CREDENTIAL_ERROR']);

async function eventsOf(record) {
  const events = await admin.events({ max: 500 });
  return events
    .filter((event) => event.time >= record.started && event.time <= record.ended && SHOWN_EVENTS.has(event.type))
    .reverse();
}

function redeem(clientId, code) {
  return admin.redeem(code, { clientId, clientSecret: CLIENT_SECRET, redirectUri: REDIRECT_URI });
}

function formatEvent(event) {
  const details = Object.entries(event.details ?? {})
    .filter(([key]) => !BORING_DETAILS.has(key))
    .map(([key, value]) => `${key}=${value}`);
  const error = event.error ? [`error=${event.error}`] : [];
  return `${event.type.padEnd(22)} ${event.ipAddress.padEnd(13)} ${[...error, ...details].join(' ')}`;
}

async function deletePasskeys(username, label) {
  const user = users[username];
  for (const credential of await admin.credentials(user.id)) {
    if (credential.type === 'webauthn-passwordless' && (!label || credential.userLabel === label)) {
      await admin.deleteCredential(user.id, credential.id);
      note(`Admin deletes the passkey "${credential.userLabel}" of ${username}.`);
    }
  }
}

// Keycloak ignores a realm update that carries only one field of the passkey policy, so this
// sends the whole policy with one value changed, and checks that it took.
async function setUserVerification(requirement) {
  const realm = await admin.realmSettings();
  const policy = Object.fromEntries(Object.entries(realm).filter(([key]) => key.startsWith('webAuthnPolicyPasswordless')));
  await admin.updateRealm({ ...policy, webAuthnPolicyPasswordlessUserVerificationRequirement: requirement });
  const now = (await admin.realmSettings()).webAuthnPolicyPasswordlessUserVerificationRequirement;
  if (now !== requirement) throw new Error(`user verification is still "${now}", not "${requirement}"`);
}

async function printFlow(alias, fromDisplayName) {
  const executions = await admin.executions(alias);
  const start = fromDisplayName ? executions.findIndex((e) => e.displayName === fromDisplayName) : 0;
  for (const execution of executions.slice(Math.max(start, 0))) {
    let config = '';
    if (execution.authenticationConfig) {
      const { config: values } = await admin.authenticatorConfig(execution.authenticationConfig);
      config = Object.entries(values).map(([key, value]) => `${key}=${value}`).join(' ');
    }
    const name = `${'  '.repeat(execution.level)}${execution.displayName}`;
    console.log(`  ${name.padEnd(46)}${execution.requirement.padEnd(13)}${config}`);
  }
}

function printAssertion(record, what) {
  const assertion = record.assertions.at(-1);
  if (!assertion) {
    note(`row ${record.n}: the browser posted no WebAuthn response`);
    return;
  }
  const clientData = decodeClientData(assertion.clientDataJSON);
  const authenticatorData = decodeAuthenticatorData(assertion.authenticatorData);
  const userId = decodeUserHandle(assertion.userHandle);
  const flags = Object.entries(authenticatorData.flags).map(([flag, set]) => `${flag}=${set}`).join(' ');
  const rpIdMatches = authenticatorData.rpIdHash === sha256Hex(RP_ID) ? 'yes' : 'no';
  console.log(`Row ${record.n}, ${what}:`);
  console.log(`  clientDataJSON     ${JSON.stringify(clientData)}`);
  console.log(`  rpIdHash           ${authenticatorData.rpIdHash.slice(0, 16)}... = SHA-256("${RP_ID}"): ${rpIdMatches}`);
  console.log(`  flags              ${flags}`);
  console.log(`  signCount          ${authenticatorData.signCount}`);
  console.log(`  userHandle         ${userId} = ${record.user}'s user ID in Keycloak: ${userId === users[record.user].id ? 'yes' : 'no'}`);
}

function printToken(record) {
  if (!record.idToken) {
    note(`row ${record.n}: no ID token`);
    return;
  }
  const { acr, auth_time: authTime, iat } = record.idToken;
  const at = (seconds) => new Date(seconds * 1000).toISOString();
  console.log(`  row ${String(record.n).padEnd(3)} ${record.network.padEnd(9)} acr=${acr}  auth_time=${at(authTime)}  iat=${at(iat)}`);
}

async function reset() {
  section('Reset');
  console.log("Deleting Anna's and Ben's one-time codes and passkeys, ending their sessions, clearing events.");
  console.log('Anna gets two required actions for her first sign-in: set up a one-time code, register a passkey.');
  users = { anna: await admin.user('anna'), ben: await admin.user('ben') };
  for (const user of Object.values(users)) {
    for (const credential of await admin.credentials(user.id)) {
      if (SECOND_FACTORS.has(credential.type)) await admin.deleteCredential(user.id, credential.id);
    }
    await admin.logout(user.id);
  }
  await admin.setRequiredActions(users.anna.id, ['CONFIGURE_TOTP', REGISTER_PASSKEY]);
  await admin.setRequiredActions(users.ben.id, []);
  await setUserVerification('required');
  await admin.clearEvents();
}

async function run() {
  const realm = await admin.realmSettings();
  section('The passkey policy (WebAuthn Passwordless Policy)');
  for (const key of ['RpId', 'UserVerificationRequirement', 'ResidentKey', 'PasskeysEnabled']) {
    console.log(`  ${key.padEnd(30)}${realm[`webAuthnPolicyPasswordless${key}`]}`);
  }
  section('Built-in browser flow, from "forms" (client portal-builtin)');
  await printFlow('browser', 'forms');
  section('browser-network flow (client portal)');
  await printFlow('browser-network');

  await reset();

  const annasPhone = new Device("Anna's phone", { synced: true });
  const bensPhone = new Device("Ben's phone", { synced: true });
  const strangersLaptop = new Device("stranger's laptop", { synced: true });

  tableHeader('First sign-in: Anna, in the store');
  const setup = await row(
    { client: 'portal', network: 'store', user: 'anna', method: 'password', device: annasPhone, label: 'password' },
    { asked: ['password', 'set up one-time code', 'register passkey'], outcome: 'signed in' },
  );
  const annasApp = setup.otpApp;

  tableHeader('Built-in browser flow, passkeys enabled, from the internet');
  await row(
    { client: 'portal-builtin', network: 'internet', user: 'anna', method: 'passkey', device: annasPhone, label: "passkey (Anna's phone)" },
    { asked: ['passkey'], outcome: 'signed in' },
  );
  await row(
    { client: 'portal-builtin', network: 'internet', user: 'anna', method: 'password', otpApp: annasApp, label: 'password' },
    { asked: ['password', 'one-time code'], outcome: 'signed in' },
  );
  await row(
    { client: 'portal-builtin', network: 'internet', user: 'ben', method: 'password', label: 'password' },
    { asked: ['password'], outcome: 'signed in' },
  );

  tableHeader('browser-network flow');
  await row(
    { client: 'portal', network: 'store', user: 'ben', method: 'password', label: 'password' },
    { asked: ['password'], outcome: 'signed in' },
  );
  const bensDeny = await row(
    { client: 'portal', network: 'internet', user: 'ben', method: 'password', label: 'password' },
    { asked: ['password'], outcome: 'denied' },
  );
  const forged = await row(
    {
      client: 'portal', network: 'internet', user: 'ben', method: 'password',
      headers: { 'X-Network-Zone': 'internal' }, label: 'password, forged X-Network-Zone',
    },
    { asked: ['password'], outcome: 'denied' },
  );
  await row(
    { client: 'portal', network: 'store', user: 'anna', method: 'password', otpApp: annasApp, label: 'password' },
    { asked: ['password'], outcome: 'signed in' },
  );
  await row(
    { client: 'portal', network: 'internet', user: 'anna', method: 'password', otpApp: annasApp, label: 'password' },
    { asked: ['password', 'one-time code'], outcome: 'signed in' },
  );
  const annasPasskey = await row(
    { client: 'portal', network: 'internet', user: 'anna', method: 'passkey', device: annasPhone, label: "passkey (Anna's phone)" },
    { asked: ['passkey'], outcome: 'signed in' },
  );

  tableHeader('A session started in the store, used on the internet');
  const inStore = await row(
    { client: 'portal', network: 'store', user: 'anna', method: 'password', keepState: true, redeem: true, label: 'password' },
    { asked: ['password'], outcome: 'signed in' },
  );
  const reused = await row(
    {
      client: 'portal', network: 'internet', user: 'anna', method: 'session', redeem: true,
      storageState: inStore.state, label: `session cookies from row ${inStore.n}`,
    },
    { asked: [], outcome: 'signed in' },
  );

  tableHeader('Registering a passkey with only a password (kc_action=webauthn-register-passwordless)');
  const strangersRegistration = await row(
    {
      client: 'portal-builtin', network: 'internet', user: 'ben', method: 'password', kcAction: REGISTER_PASSKEY,
      device: strangersLaptop, label: "password, on a stranger's laptop",
    },
    { asked: ['password', 'register passkey'], outcome: 'signed in' },
  );
  const strangersPasskey = await row(
    { client: 'portal', network: 'internet', user: 'ben', method: 'passkey', device: strangersLaptop, label: "passkey (stranger's laptop)" },
    { asked: ['passkey'], outcome: 'signed in' },
  );
  await deletePasskeys('ben');
  const deletedPasskey = await row(
    { client: 'portal', network: 'internet', user: 'ben', method: 'passkey', device: strangersLaptop, label: "deleted passkey (stranger's laptop)" },
    { asked: ['passkey'], outcome: 'rejected' },
  );
  await row(
    {
      client: 'portal', network: 'internet', user: 'ben', method: 'password', kcAction: REGISTER_PASSKEY,
      device: strangersLaptop, label: "password, on a stranger's laptop",
    },
    { asked: ['password'], outcome: 'denied' },
  );
  await row(
    {
      client: 'portal', network: 'store', user: 'ben', method: 'password', kcAction: REGISTER_PASSKEY,
      device: bensPhone, label: "password, on Ben's phone",
    },
    { asked: ['password', 'register passkey'], outcome: 'signed in' },
  );
  await deletePasskeys('ben');

  tableHeader('User verification');
  await setUserVerification('discouraged');
  note('Admin sets the passkey policy\'s user verification to "discouraged", to stop the PIN and fingerprint prompts.');
  const discouraged = await row(
    { client: 'portal', network: 'internet', user: 'anna', method: 'passkey', device: annasPhone, label: "passkey (Anna's phone)" },
    { asked: ['passkey'], outcome: 'signed in' },
  );
  await setUserVerification('required');
  note('Admin sets it back to "required".');
  const notVerified = await row(
    {
      client: 'portal', network: 'internet', user: 'anna', method: 'passkey', device: annasPhone, userVerified: false,
      label: 'passkey, fingerprint fails',
    },
    { asked: ['passkey'], outcome: 'rejected' },
  );

  section('What the browser posted to Keycloak, decoded');
  printAssertion(annasPasskey, 'user verification required');
  printAssertion(discouraged, 'user verification discouraged');

  section('What Keycloak recorded (login events; 10.10.0.x is the store, 203.0.113.x the internet)');
  const shown = [bensDeny, forged, annasPasskey, inStore, reused, strangersRegistration, strangersPasskey, deletedPasskey, discouraged, notVerified];
  for (const record of shown) {
    console.log(`Row ${record.n}:`);
    for (const event of await eventsOf(record)) console.log(`  ${formatEvent(event)}`);
  }

  section(`ID tokens of rows ${inStore.n} and ${reused.n}: one sign-in, used on two networks`);
  printToken(inStore);
  printToken(reused);
}

const startedAt = Date.now();
try {
  await run();
  section('Result');
  const seconds = Math.round((Date.now() - startedAt) / 1000);
  console.log(failures === 0
    ? `All ${rows.length} rows as README.md describes them (${seconds} s).`
    : `${failures} of ${rows.length} rows differ from README.md.`);
  process.exitCode = failures === 0 ? 0 : 1;
} catch (error) {
  console.error(`\nStopped: ${error.stack ?? error.message}`);
  process.exitCode = 2;
} finally {
  await setUserVerification('required').catch(() => {});
  await Promise.all(Object.values(browsers).map((browser) => browser.close()));
}
