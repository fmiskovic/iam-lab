// Signs in through Keycloak's login pages the way a person at a browser would: it reads which
// page Keycloak shows and answers it, until Keycloak redirects to the app or shows an error.
import { setTimeout as sleep } from 'node:timers/promises';
import { AuthenticatorApp } from './totp.mjs';

export const SSO_URL = 'https://sso.lab';
export const REALM = 'passkeys';
export const REDIRECT_URI = 'https://app.lab/callback';

const MAX_PAGES = 8;
const NAVIGATION_TIMEOUT_MS = 15_000;
const SETTLE_RETRIES = 6;

export function authorizationUrl(clientId, { kcAction } = {}) {
  const params = new URLSearchParams({
    client_id: clientId,
    response_type: 'code',
    scope: 'openid',
    redirect_uri: REDIRECT_URI,
    state: 'lab',
  });
  if (kcAction) params.set('kc_action', kcAction);
  return `${SSO_URL}/realms/${REALM}/protocol/openid-connect/auth?${params}`;
}

/** Which Keycloak page the tab shows, or 'app' once Keycloak redirected to the app. */
async function screenOf(page, redirect) {
  for (let attempt = 0; attempt < SETTLE_RETRIES; attempt++) {
    if (redirect.url) return 'app';
    await page.waitForLoadState('domcontentloaded').catch(() => {});
    const has = async (selector) => (await page.locator(selector).count()) > 0;
    if (await has('#kc-error-message')) return 'error';
    if (await has('#kc-totp-secret-key, #mode-manual')) return 'otp-setup';
    if (await has('#otp')) return 'otp';
    if (await has('#registerWebAuthn')) return 'passkey-setup';
    if (await has('#username, #password')) return 'login';
    await sleep(250); // between pages
  }
  return 'unknown';
}

/** Runs an action that makes the tab load the next page, and waits for it. */
async function andWait(page, action) {
  await Promise.all([
    page.waitForEvent('framenavigated', {
      predicate: (frame) => frame === page.mainFrame(),
      timeout: NAVIGATION_TIMEOUT_MS,
    }),
    action(),
  ]);
  await page.waitForLoadState('domcontentloaded').catch(() => {});
}

async function errorText(page) {
  const alert = page.locator('#kc-error-message, [class*="alert-title"], #input-error, .kc-feedback-text').first();
  return (await alert.count()) ? (await alert.innerText()).trim().replace(/\s+/g, ' ') : '(no message)';
}

/**
 * @param {import('playwright').Browser} browser the store or the internet browser
 * @param {object} how
 * @param {string} how.clientId
 * @param {'password'|'passkey'|'session'} how.method what the person uses on the login page
 * @param {string} [how.username]
 * @param {string} [how.password]
 * @param {import('./device.mjs').Device} [how.device] plugged in, for passkeys
 * @param {boolean} [how.userVerified] false: the device's PIN or fingerprint check fails
 * @param {AuthenticatorApp} [how.otpApp] for one-time codes
 * @param {object} [how.headers] extra request headers, sent with every request
 * @param {object} [how.storageState] cookies from an earlier sign-in
 * @param {string} [how.kcAction] an application-initiated action, e.g. webauthn-register-passwordless
 * @param {boolean} [how.keepState] return the tab's cookies
 * @returns {Promise<{outcome: string, asked: string[], code?: string, otpApp?: AuthenticatorApp,
 *   assertions: object[], state?: object}>}
 */
export async function signIn(browser, how) {
  const context = await browser.newContext({ storageState: how.storageState, extraHTTPHeaders: how.headers });
  try {
    const page = await context.newPage();
    const device = how.device ? await how.device.plugInto(page, { userVerified: how.userVerified ?? true }) : null;

    // Nothing listens on app.lab, so the tab ends on an error page. What matters is the
    // redirect itself: Keycloak sends the browser there only after a successful sign-in.
    const redirect = { url: null };
    const assertions = []; // WebAuthn responses the page posted to Keycloak
    page.on('request', (request) => {
      if (request.isNavigationRequest() && request.url().startsWith(`${REDIRECT_URI}?`)) {
        redirect.url = request.url();
      }
      if (request.method() !== 'POST') return;
      const form = new URLSearchParams(request.postData() ?? '');
      if (form.get('authenticatorData')) assertions.push(Object.fromEntries(form)); // empty on browser errors
    });
    // Keycloak asks for a label right after a passkey is created (window.prompt).
    page.on('dialog', (dialog) => dialog.accept(how.device?.name ?? 'passkey'));

    const result = await walk(page, how, { device, assertions, redirect });
    if (device) await device.unplug();
    if (how.keepState) result.state = await context.storageState();
    return result;
  } finally {
    await context.close();
  }
}

async function walk(page, how, { device, assertions, redirect }) {
  const asked = [];
  let otpApp = how.otpApp;
  const done = (outcome, extra = {}) => ({ outcome, asked, otpApp, assertions, ...extra });
  const confirmOnDevice = (action) => {
    if (!device) throw new Error(`Keycloak asked ${how.username ?? 'the user'} for a passkey, but no device is plugged in`);
    return device.confirm(action);
  };

  // A session cookie can make Keycloak redirect straight to the app, which doesn't resolve.
  await page.goto(authorizationUrl(how.clientId, { kcAction: how.kcAction })).catch((error) => {
    if (!redirect.url) throw error;
  });

  for (let pages = 0; pages < MAX_PAGES; pages++) {
    const screen = await screenOf(page, redirect);
    const last = asked.at(-1);
    switch (screen) {
      case 'app':
        return done('signed in', { code: new URL(redirect.url).searchParams.get('code') ?? undefined });
      case 'error':
        return done(`denied: ${await errorText(page)}`);
      case 'login':
        // Back on the login page after answering it: Keycloak didn't accept the answer.
        if (last === 'password' || last === 'passkey') return done(`rejected: ${await errorText(page)}`);
        if (how.method === 'passkey') {
          asked.push('passkey');
          await confirmOnDevice(() => andWait(page, () => page.click('#authenticateWebAuthnButton')));
        } else {
          asked.push('password');
          await page.fill('#username', how.username);
          await page.fill('#password', how.password);
          await andWait(page, () => page.click('#kc-login'));
        }
        break;
      case 'otp':
        if (last === 'one-time code') return done(`rejected: ${await errorText(page)}`);
        if (!otpApp) throw new Error(`Keycloak asked ${how.username} for a one-time code, but there is no app`);
        asked.push('one-time code');
        await page.fill('#otp', await otpApp.nextCode());
        await andWait(page, () => page.click('#kc-login'));
        break;
      case 'otp-setup':
        if ((await page.locator('#kc-totp-secret-key').count()) === 0) {
          await andWait(page, () => page.click('#mode-manual')); // "Unable to scan?" shows the key
          break;
        }
        asked.push('set up one-time code');
        otpApp = new AuthenticatorApp(await page.locator('#kc-totp-secret-key').innerText());
        await page.fill('#totp', await otpApp.nextCode());
        await page.fill('#userLabel', 'authenticator app');
        await andWait(page, () => page.click('#saveTOTPBtn'));
        break;
      case 'passkey-setup':
        if (last === 'register passkey') return done(`rejected: ${await errorText(page)}`);
        asked.push('register passkey');
        await confirmOnDevice(() => andWait(page, () => page.click('#registerWebAuthn')));
        break;
      default:
        return done(`stopped at "${await page.title()}" (${page.url()})`);
    }
  }
  return done(`stopped after ${MAX_PAGES} pages at ${page.url()}`);
}
