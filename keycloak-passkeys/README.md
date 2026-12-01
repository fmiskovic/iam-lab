# Keycloak passkeys lab

Companion lab for **[Keycloak Passkeys: Do You Still Need MFA?](https://iamfilip.dev/posts/keycloak-passkeys/)**.

Runs Keycloak 26.8.2 behind two reverse proxies, one in a store network and one facing the internet, both answering for the same hostname, `sso.lab`. Two scripted Chromium browsers, one in each network, sign Anna and Ben in with passwords, one-time codes, passkeys and an existing session. They go through two flows: Keycloak's built-in browser flow, and `browser-network`, which asks for more outside the store. [`scenarios.mjs`](browser/scenarios.mjs) checks 19 sign-ins against the results below.

> **The passkeys are Chrome virtual authenticators.** Chrome's DevTools protocol can attach a [virtual authenticator](https://developer.chrome.com/docs/devtools/webauthn) to a tab. It creates real WebAuthn credentials and signs real assertions, and Keycloak verifies them like any other. It stands in for a phone or a laptop; the lab can switch off its fingerprint check and copy its passkeys from one browser to the other, the way one phone moves between networks. It doesn't show the operating system's passkey dialogs, and it doesn't sync through iCloud or Google, or sign in across devices with a QR code.

## Requirements

- Docker with Compose v2. That's all: Terraform, Maven, Java, Node.js and Chromium run in containers.
- About 3 GB of disk, mostly for Playwright's Chromium image. The first build also downloads Keycloak's Maven dependencies to compile the network condition.
- No ports on your machine. Keycloak is reachable only through the lab's two proxies, inside Docker, so it doesn't clash with the other labs in this repo.

## Run it

```bash
git clone https://github.com/fmiskovic/iam-lab.git
cd iam-lab/keycloak-passkeys

docker compose up -d --build --wait      # certificates, Keycloak with the network condition, two proxies, two browsers
docker compose run --rm terraform        # provision the passkeys realm
docker compose run --rm scenarios        # 19 sign-ins from the store and from the internet (under a minute)
```

`scenarios` resets Anna and Ben first: it deletes their one-time codes and passkeys, ends their sessions and clears the realm's events, so you can run it again. Each row is compared with the table below. A row that differs is marked `FAIL`, and the run exits with status 1.

Keycloak runs in dev mode and keeps its database inside its container. If the container is recreated (for example after you edit `docker-compose.yml`), run `terraform` again.

Clean up, including the certificates and the Terraform state:

```bash
docker compose --profile tools down -v
```

## The setup

```mermaid
flowchart LR
    subgraph store["store network (10.10.0.0/24)"]
        BS["browser-store"]
        PS["proxy-store<br/>sets X-Network-Zone: internal"]
    end
    subgraph internet["internet (203.0.113.0/24)"]
        BI["browser-internet"]
        PI["proxy-internet<br/>removes X-Network-Zone"]
    end
    BS -- "https://sso.lab" --> PS
    BI -- "https://sso.lab" --> PI
    PS --> KC["Keycloak 26.8.2<br/>hostname https://sso.lab"]
    PI --> KC
    SC["scenarios.mjs"] -. drives .-> BS
    SC -. drives .-> BI
```

- **One hostname, two paths.** Each proxy has the network alias `sso.lab` in its own network, so the name resolves to the store proxy in the store and to the internet proxy on the internet, like split-horizon DNS. Keycloak runs with `--hostname=https://sso.lab`, so the issuer and the passkeys' relying party ID are the same on both paths.
- **HTTPS.** [`certs.sh`](certs.sh) creates a lab CA and a certificate for `sso.lab`, then deletes the CA's key. The browsers trust the CA through Chromium's NSS database; passkeys need a secure context.
- **The network decision.** The store proxy sets `X-Network-Zone: internal` on every request, the internet proxy removes the header ([`proxy/`](proxy/)). Keycloak reads `X-Forwarded-*` only from the two proxies (`--proxy-trusted-addresses`).

| User | Credentials |
|---|---|
| `anna` | password; at her first sign-in, in the store, she sets up a one-time code and registers a passkey on her phone |
| `ben` | password only |

| Client | Browser flow |
|---|---|
| `portal-builtin` | Keycloak's built-in `browser` flow, with passkeys enabled in the realm |
| `portal` | `browser-network` ([`flows.tf`](terraform/flows.tf)) |

`browser-network`, as `scenarios.mjs` prints it from the admin API:

```text
Cookie                                        ALTERNATIVE
browser-network forms                         ALTERNATIVE
  Username Password Form                      REQUIRED
  outside with a password                     CONDITIONAL
    Condition - network zone                  REQUIRED     header=X-Network-Zone zone=internal negate=true
    Condition - credential                    REQUIRED     credentials=webauthn-passwordless included=false
    outside one-time code                     CONDITIONAL
      Condition - user configured             REQUIRED
      OTP Form                                REQUIRED
    outside no second factor                  CONDITIONAL
      Condition - sub-flow executed           REQUIRED     flow_to_check=outside one-time code check_result=not-executed
      Deny access                             REQUIRED     denyErrorMessage=Outside the store, sign in with a passkey or a one-time code.
```

*Condition - network zone* is the one condition Keycloak doesn't have. It's a small provider in [`keycloak/src`](keycloak/src/main/java/dev/iamfilip/lab), built into the Keycloak image: true when the request didn't come with `X-Network-Zone: internal`, including when the header is missing.

## Results

| # | Flow | Network | User | Signs in with | Keycloak asks for | Result |
|---|---|---|---|---|---|---|
| 1 | network | store | anna | password | password, set up one-time code, register passkey | signed in |
| 2 | built-in | internet | anna | passkey | passkey | signed in |
| 3 | built-in | internet | anna | password | password, one-time code | signed in |
| 4 | built-in | internet | ben | password | password | **signed in** |
| 5 | network | store | ben | password | password | signed in |
| 6 | network | internet | ben | password | password | denied |
| 7 | network | internet | ben | password, sends `X-Network-Zone: internal` | password | denied |
| 8 | network | store | anna | password | password | signed in |
| 9 | network | internet | anna | password | password, one-time code | signed in |
| 10 | network | internet | anna | passkey | passkey | signed in |
| 11 | network | store | anna | password | password | signed in |
| 12 | network | internet | anna | the session cookies from row 11 | nothing | **signed in** |
| 13 | built-in | internet | ben | password, with `kc_action=webauthn-register-passwordless`, on a stranger's laptop | password, register passkey | **signed in, passkey registered** |
| 14 | network | internet | ben | the stranger's passkey | passkey | **signed in** |
| 15 | network | internet | ben | the same passkey, after an admin deleted it | passkey | rejected |
| 16 | network | internet | ben | password, with `kc_action`, on the stranger's laptop | password | denied |
| 17 | network | store | ben | password, with `kc_action`, on his own phone | password, register passkey | signed in, passkey registered |
| 18 | network | internet | anna | passkey, policy's user verification set to `discouraged` | passkey | **signed in, without a fingerprint** |
| 19 | network | internet | anna | passkey, user verification `required`, fingerprint fails | passkey | rejected |

After the rows, the script prints:

- the WebAuthn responses of rows 10 and 18 as the browser posted them, decoded: client data, relying party ID hash, flags (`UV=1` against `UV=0`), user handle
- the login events Keycloak recorded for the interesting rows, with the address each came from (`10.10.0.x` is the store, `203.0.113.x` the internet)
- the `acr` and `auth_time` of the ID tokens of rows 11 and 12: `acr=1` in the store, `acr=0` on the internet, the same `auth_time`

## Look around

Keycloak's log has a line for every evaluation of the network condition, and WebAuthn's verdicts at debug level:

```bash
docker compose logs keycloak | grep -E 'NetworkZoneCondition|WebAuthnAuthenticator'
```

The admin console isn't reachable from your machine: Keycloak's hostname is `sso.lab`, which resolves only inside the lab's networks. Use `kcadm.sh` inside the container instead:

```bash
docker compose exec keycloak /opt/keycloak/bin/kcadm.sh config credentials \
  --server http://localhost:8080 --realm master --user admin --password admin
docker compose exec keycloak /opt/keycloak/bin/kcadm.sh get authentication/flows/browser-network/executions -r passkeys
docker compose exec keycloak /opt/keycloak/bin/kcadm.sh get events -r passkeys --limit 10
```

## Files

| File | Contents |
|---|---|
| [`docker-compose.yml`](docker-compose.yml) | The networks, Keycloak, the two proxies, the two browsers, Terraform and the scenario runner |
| [`certs.sh`](certs.sh) | The lab CA and the certificate for `sso.lab` |
| [`proxy/store.conf`](proxy/store.conf), [`proxy/internet.conf`](proxy/internet.conf) | nginx: the store proxy sets `X-Network-Zone`, the internet proxy removes it |
| [`keycloak/`](keycloak/) | *Condition - network zone* and its unit tests, and the Keycloak image that includes it |
| [`terraform/realm.tf`](terraform/realm.tf) | The realm, the passkey policy, events |
| [`terraform/flows.tf`](terraform/flows.tf) | The `browser-network` flow |
| [`terraform/clients.tf`](terraform/clients.tf), [`terraform/users.tf`](terraform/users.tf) | `portal`, `portal-builtin`, Anna and Ben |
| [`browser/server.mjs`](browser/server.mjs) | One Chromium per network, trusting the lab CA |
| [`browser/scenarios.mjs`](browser/scenarios.mjs) | The 19 sign-ins, and the checks against the table above |
| [`browser/lib/`](browser/lib/) | Virtual authenticator, login page driver, one-time codes, WebAuthn decoding, admin API, with unit tests |

Unit tests: the Java ones run in the Keycloak image build. The Node.js ones:

```bash
docker compose run --rm --no-deps scenarios node --test
```

## Lab shortcuts - don't copy these to production

- Keycloak runs in dev mode with `admin`/`admin`. Both clients share a fixed secret, the users have fixed passwords, and the scenario runner and Terraform use the admin password.
- `X-Network-Zone: internal` is a fixed value, and the condition trusts it from anything that reaches Keycloak. Here only the backend network does. In production, make sure no path reaches Keycloak without passing a proxy that sets or removes the header, and consider a secret value or mutual TLS between proxy and Keycloak.
- The scenario runner reads the passkeys' private keys out of Chrome's virtual authenticator, to move them between the two browsers. Real passkeys don't leave the device, except through the passkey provider's own encrypted sync.
- `scenarios.mjs` changes the passkey policy's user verification during the run and sets it back to `required`, also when it fails.
- The lab CA is trusted only inside the two browser containers, and its certificates are valid for 90 days. `docker compose --profile tools down -v` removes them; the next `up` creates new ones.
