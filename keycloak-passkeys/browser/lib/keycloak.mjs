// Keycloak's admin REST API and token endpoint, called inside the Docker network
// (http://keycloak:8080). Browsers never use this address; they go through the proxies.

const TOKEN_REUSE_MS = 30_000; // admin-cli tokens live 60 seconds

export class KeycloakAdmin {
  #token = null;
  #tokenTime = 0;

  constructor(baseUrl, realm, { username = 'admin', password = 'admin' } = {}) {
    this.baseUrl = baseUrl;
    this.realm = realm;
    this.username = username;
    this.password = password;
  }

  async #bearer() {
    if (!this.#token || Date.now() - this.#tokenTime > TOKEN_REUSE_MS) {
      const response = await fetch(`${this.baseUrl}/realms/master/protocol/openid-connect/token`, {
        method: 'POST',
        body: new URLSearchParams({
          client_id: 'admin-cli',
          grant_type: 'password',
          username: this.username,
          password: this.password,
        }),
      });
      if (!response.ok) throw new Error(`admin token: HTTP ${response.status} ${await response.text()}`);
      this.#token = (await response.json()).access_token;
      this.#tokenTime = Date.now();
    }
    return this.#token;
  }

  async request(method, path, body) {
    const response = await fetch(`${this.baseUrl}/admin/realms/${this.realm}${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${await this.#bearer()}`,
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const text = await response.text();
    if (!response.ok) throw new Error(`${method} ${path}: HTTP ${response.status} ${text}`);
    return text ? JSON.parse(text) : null;
  }

  async user(username) {
    const [user] = await this.request('GET', `/users?username=${encodeURIComponent(username)}&exact=true`);
    if (!user) throw new Error(`no user ${username} in realm ${this.realm}. Run: docker compose run --rm terraform`);
    return user;
  }

  credentials(userId) {
    return this.request('GET', `/users/${userId}/credentials`);
  }

  deleteCredential(userId, credentialId) {
    return this.request('DELETE', `/users/${userId}/credentials/${credentialId}`);
  }

  setRequiredActions(userId, requiredActions) {
    return this.request('PUT', `/users/${userId}`, { requiredActions });
  }

  logout(userId) {
    return this.request('POST', `/users/${userId}/logout`);
  }

  /** Login events, newest first. */
  events(query) {
    return this.request('GET', `/events?${new URLSearchParams(query)}`);
  }

  clearEvents() {
    return this.request('DELETE', '/events');
  }

  realmSettings() {
    return this.request('GET', '');
  }

  updateRealm(partial) {
    return this.request('PUT', '', partial);
  }

  executions(flowAlias) {
    return this.request('GET', `/authentication/flows/${encodeURIComponent(flowAlias)}/executions`);
  }

  authenticatorConfig(id) {
    return this.request('GET', `/authentication/config/${id}`);
  }

  /** Redeems an authorization code at the token endpoint, as the app's backend would. */
  async redeem(code, { clientId, clientSecret, redirectUri }) {
    const response = await fetch(`${this.baseUrl}/realms/${this.realm}/protocol/openid-connect/token`, {
      method: 'POST',
      body: new URLSearchParams({
        grant_type: 'authorization_code',
        code,
        redirect_uri: redirectUri,
        client_id: clientId,
        client_secret: clientSecret,
      }),
    });
    const tokens = await response.json();
    if (!response.ok) throw new Error(`code redemption: HTTP ${response.status} ${JSON.stringify(tokens)}`);
    return tokens;
  }
}

/** The payload of a JWT, decoded but not verified: the lab only reads what Keycloak issued. */
export function jwtPayload(token) {
  return JSON.parse(Buffer.from(token.split('.')[1], 'base64url').toString('utf8'));
}
