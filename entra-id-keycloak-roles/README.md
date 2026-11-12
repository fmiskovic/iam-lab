# Entra ID groups to Keycloak roles lab

Companion lab for **[Map Entra ID App Roles, Not Groups, to Keycloak](https://iamfilip.dev/posts/entra-id-keycloak-roles/)**.

Runs Keycloak 26.8.1 in Docker with a stand-in for Microsoft Entra ID, and provisions four realms with Terraform. Each realm turns an Entra ID sign-in into the realm role `inventory-manager` in a slightly different way. [`scenarios.sh`](scenarios.sh) signs Alice and Bob in through all four, changes their group memberships, signs them in again, and compares the role Keycloak grants with what the directory says. It then diagnoses the case where they disagree.

> **The Entra ID here is a stand-in.** [`entra/`](entra/) is a small Go service that serves Entra ID's v2.0 endpoints and issues ID tokens shaped the way [Microsoft documents them](https://learn.microsoft.com/en-us/entra/identity-platform/id-token-claims-reference): group object IDs in `groups`, the overage claim past 200 groups, app roles in `roles`, a `sub` that differs per app. It has no passwords and no Microsoft Graph. Keycloak, its mappers and sync modes, and every result are real.

## Requirements

- Docker with Compose v2
- `curl` and `jq`
- Ports 8080 and 8090 free on localhost. If another lab from this repo is running, stop it first (`docker compose stop` in its folder).

Terraform runs in a container and the stand-in is built in one, so you need neither Terraform nor Go installed.

## Run it

```bash
git clone https://github.com/fmiskovic/iam-lab.git
cd iam-lab/entra-id-keycloak-roles

docker compose up -d --build --wait      # build the Entra ID stand-in, start it and Keycloak
docker compose run --rm terraform        # provision the four realms
./scenarios.sh                           # sign in, change the directory, sign in again (about 5 seconds)
```

`scenarios.sh` resets the directory and deletes Alice and Bob from Keycloak first, so you can run it again. Every row is checked against the results below: what Entra ID sent, what the directory says (read from the stand-in) and what Keycloak granted. A row that differs is marked `FAIL`, and the script exits with status 1.

Keycloak's admin console is at <http://localhost:8080> (`admin` / `admin`). To sign in through the stand-in in a browser, open <http://localhost:8080/realms/groups-force/account> and choose *Entra ID (lab stand-in)*. Use `localhost`, not `127.0.0.1`: the stand-in's app registrations accept only redirect URIs on `http://localhost:8080`, like a real app registration accepts only the URIs registered for it.

Clean up, including the Terraform state volume:

```bash
docker compose --profile tools down -v
```

## The directory

| User | Groups | App role in the `app-roles` app registration |
|---|---|---|
| `alice@iamlab.example` | Inventory Managers, All Employees (2) | `Inventory.Manage`, through Inventory Managers |
| `bob@iamlab.example` | Inventory Managers, All Employees, Project 001 to Project 198 (200) | `Inventory.Manage`, through Inventory Managers |

Inventory Managers has the object ID `1dee50ea-d643-422f-b847-821f98094c55`. Halfway through, `scenarios.sh` changes two memberships through the stand-in's `/_lab/memberships` endpoint, the way an admin would in the Entra admin center:

- Bob joins Project 199. He's now in 201 groups, one over Entra ID's limit for the `groups` claim in a JWT.
- Alice leaves Inventory Managers.

So afterwards the directory says Alice should no longer have `inventory-manager` and Bob still should.

## The realms

| Realm | Mapper reads | Sync mode | App registration |
|---|---|---|---|
| `groups-import` | `groups` contains the Inventory Managers object ID | `IMPORT` | emits security groups |
| `groups-default` | the same | not set: the Terraform provider's default, `LEGACY` | emits security groups |
| `groups-force` | the same | `FORCE` | emits security groups |
| `app-roles` | `roles` contains `Inventory.Manage` | `FORCE` | emits no groups, app role assigned to Inventory Managers |

Each realm has an OIDC identity provider `entra` pointing at the stand-in, one *Claim to Role* mapper (`keycloak_attribute_to_role_identity_provider_mapper`), a realm role `inventory-manager`, and a confidential client `portal` that `scenarios.sh` signs in through.

## Results

Every sign-in gives both users `inventory-manager` in all four realms. Refreshing the token in the same Keycloak session after the directory change still gives both of them the role everywhere: Keycloak doesn't ask Entra ID. The next sign-in through Entra ID gives:

| Realm | Alice (left the group) | Bob (201 groups) |
|---|---|---|
| `groups-import` | keeps the role | keeps the role |
| `groups-default` | loses the role | loses the role |
| `groups-force` | loses the role | loses the role |
| `app-roles` | loses the role | keeps the role |

Only `app-roles` matches the directory. The script then shows how to find out why Bob has no role in `groups-force`: his role mappings, the mapper and sync mode, the ID token Entra ID sent (stored by Keycloak and read through the [broker token endpoint](https://www.keycloak.org/docs/latest/server_development/#_identity-brokering-apis)), and the events Keycloak recorded.

## Check against your own tenant

The stand-in follows Microsoft's documentation, but you can compare it with a real token. With a test tenant where you may register apps, [`real_tenant.tf`](terraform/real_tenant.tf) adds a second identity provider, `entra-real`, to the `app-roles` realm.

1. In the Entra admin center, **App registrations > New registration**: single tenant, redirect URI of type *Web*: `http://localhost:8080/realms/app-roles/broker/entra-real/endpoint`.
2. **Certificates & secrets**: create a client secret with a short expiry.
3. **Token configuration**: *Add groups claim*, *Security groups*. *Add optional claim*, token type *ID*: `email`, `family_name`, `given_name`.
4. **App roles > Create app role**: allowed member types *Users/Groups*, value `Inventory.Manage`.
5. In **Enterprise applications**, open the app, **Users and groups > Add user/group**: assign your test user (or a group, with Entra ID P1 or P2) to `Inventory.Manage`.

Then provision with your values and sign in once in a browser:

```bash
docker compose run --rm \
  -e TF_VAR_real_tenant_id=<directory (tenant) ID> \
  -e TF_VAR_real_client_id=<application (client) ID> \
  -e TF_VAR_real_client_secret='<secret value>' \
  terraform
./real-tenant.sh
```

`real-tenant.sh` prints a URL to open, asks for the address your browser ends on, and prints the ID token's header and claims: names and types, with the values that identify you left out, except `roles` and `ver`. The URL asks for a new sign-in (`prompt=login`), so Entra ID asks for your password every time. Without it, a second run in the same browser would reuse the Keycloak session from the first, never reach Entra ID, and show the token from the first sign-in again.

### Check the groups overage

The stand-in replaces the `groups` claim with an [overage claim](https://learn.microsoft.com/en-us/entra/identity-platform/id-token-claims-reference#groups-overage-claim) once a user is in more than 200 groups, as Microsoft documents it. Bob's results depend on that, so your tenant can confirm it: [`overage-groups.sh`](overage-groups.sh) puts your test user in 201 new security groups and deletes them again. You need the `entra-real` setup above, including the groups claim from step 3, and the [Azure CLI](https://learn.microsoft.com/en-us/cli/azure/install-azure-cli), signed in with an account that may create groups in the test tenant.

```bash
az login --tenant <directory (tenant) ID> --allow-no-subscriptions
./overage-groups.sh add <directory (tenant) ID> <test user's UPN>   # create 201 groups, the user in each
./real-tenant.sh                                                    # sign in again
./overage-groups.sh remove <directory (tenant) ID>                  # delete the groups
```

`overage-groups.sh` stops if the Azure CLI is signed in to any other tenant than the one you name. It creates the groups through Microsoft Graph in batches of 20, named `iam-lab-overage-001` to `iam-lab-overage-201`. `add` refuses to run while groups from an earlier run exist, and `remove` deletes every group whose name starts with `iam-lab-overage-`.

`real-tenant.sh` ends with one line about groups: how many the `groups` claim lists, or that it's missing and `_claim_names` points to Microsoft Graph instead. If Entra ID behaves like the stand-in, you get the second, `roles` is still `["Inventory.Manage"]`, and Keycloak still grants `inventory-manager`: app roles aren't subject to the overage.

When you're done, `docker compose run --rm terraform` without the variables removes `entra-real` again. Delete the client secret too.

## Files

| File | Contents |
|---|---|
| [`terraform/realms.tf`](terraform/realms.tf) | The four variants, realms, the `inventory-manager` role, event settings |
| [`terraform/identity_provider.tf`](terraform/identity_provider.tf) | The `entra` identity provider and its mapper |
| [`terraform/clients.tf`](terraform/clients.tf) | The `portal` client and its role scope mappings |
| [`terraform/real_tenant.tf`](terraform/real_tenant.tf) | Optional: your own tenant as identity provider `entra-real` |
| [`entra/`](entra/) | The Entra ID stand-in and its unit tests ([`golang-jwt`](https://github.com/golang-jwt/jwt) v5.3.1) |
| [`scenarios.sh`](scenarios.sh) | Signs in, changes the directory, signs in again, diagnoses |
| [`real-tenant.sh`](real-tenant.sh) | Optional: one sign-in through your own tenant, token shape without your values |
| [`overage-groups.sh`](overage-groups.sh) | Optional: puts your test user in 201 groups of your own tenant, and deletes them again |

Unit tests of the stand-in, if you have Go 1.27:

```bash
cd entra && go test -race ./...
```

## Lab shortcuts - don't copy these to production

- Keycloak runs in dev mode with `admin`/`admin`; the app registrations and `portal` have fixed client secrets. Terraform and `scenarios.sh` authenticate with the admin password.
- The identity providers store Entra ID's tokens and let new users read them (`store_token`, `add_read_token_role_on_create`), so the script can show what Entra ID sent. Stored tokens are credentials kept in Keycloak's database. Keycloak deprecated this V1 broker token API in 26.7; V2 restricts it to confidential clients you allow per identity provider.
- The stand-in signs anyone in as the user named in `login_hint`, without a password, and its `/_lab` endpoints change the directory without authentication. Both ports are bound to localhost.
- The stand-in uses `http://localhost:8090` as its issuer. Real Entra ID uses `https://login.microsoftonline.com/<tenant ID>/v2.0`.
