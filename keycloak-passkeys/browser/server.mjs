// Runs one Chromium that scenarios.mjs drives over a WebSocket. Two containers run this, one
// in the store network and one in the internet network. Which network the container is in
// decides where sso.lab resolves: to the store proxy or to the internet proxy.
import { execFileSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { chromium } from 'playwright';

const PORT = 3000;
const CA_FILE = '/certs/ca.crt';

// Chromium on Linux reads trusted CAs from the user's NSS database. Passkeys need a secure
// context, so the lab CA must be trusted, not just clicked through.
function trustLabCa() {
  const dir = join(homedir(), '.pki', 'nssdb');
  mkdirSync(dir, { recursive: true });
  const db = `sql:${dir}`;
  try {
    execFileSync('certutil', ['-d', db, '-L'], { stdio: 'ignore' });
  } catch {
    execFileSync('certutil', ['-d', db, '-N', '--empty-password']);
  }
  execFileSync('certutil', ['-d', db, '-A', '-t', 'C,,', '-n', 'iam-lab passkeys CA', '-i', CA_FILE]);
}

trustLabCa();
const server = await chromium.launchServer({ host: '0.0.0.0', port: PORT, wsPath: '/chromium' });
console.log(`Chromium for the ${process.env.NETWORK ?? 'unnamed'} network: ${server.wsEndpoint()}`);

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, async () => {
    await server.close();
    process.exit(0);
  });
}
