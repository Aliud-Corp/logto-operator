# Using logtoctl

`logtoctl` reconciles a self-hosted Logto with a `LogtoConfig` document, through Logto's Management API only. It
never writes to Logto's database. [examples/reference.yaml](../examples/reference.yaml) declares every kind
supported today.

## Supported Logto versions

Logto OSS **1.44, 1.45, 1.46 and 1.47** today
([api/logto/versions.txt](../api/logto/versions.txt)). Every kind is tested against a real Logto of each of them. A
field the document declares that the target Logto does not accept is refused at plan time, before any write: the
target's own API spec decides.

`logtoctl` recognises the version from the API spec the target serves. A Logto whose spec is none of the supported
ones (an older or newer minor, a patched build) is refused, because its behaviour was never tested; pass
`--allow-untested-logto` to run anyway, at your own risk.

## Install and build

Each [release](https://github.com/Aliud-Corp/logto-operator/releases) carries a static binary per platform,
`logtoctl_<version>_<os>_<arch>.tar.gz` (linux and darwin, amd64 and arm64), and `checksums.txt`. With mise:

```bash
mise use github:Aliud-Corp/logto-operator@<version>
```

From a checkout:

```bash
mise install      # the pinned toolchain
task build        # writes bin/logtoctl, a static binary
```

## The document

```yaml
apiVersion: logto.aliud.fr/v1alpha1
kind: LogtoConfig
metadata: {name: example}
spec:
  endpoint: https://auth.example.test          # where the Management API answers
  credentials:
    clientId: {valueFrom: {env: LOGTO_CLIENT_ID}}
    clientSecret: {valueFrom: {env: LOGTO_CLIENT_SECRET}}
    tokenEndpoint: https://console.example.test # only for the m-default route (see below)
  variables: {zone: example.test}              # usable as ${zone} in string fields
  # connectors, customProfileFields, captchaProvider, signInExperience, resources, organizationScopes,
  # organizationRoles, roles, applications, cimd, webhooks, jwtCustomizer, idToken, accountCenter,
  # emailTemplates, customPhrases:
  # see examples/reference.yaml
```

- **Strict.** An unknown key fails with its path, and `${name}` only reads `spec.variables`. Every rule is checked
  before any call: the document's JSON Schema (`api/v1alpha1/logtoconfig.schema.json`, the same rules as the CRD:
  required fields, URLs, colours, enums), then unique names, references that resolve, SMTP templates, distinct
  audiences, and so on.
- **Secrets are never written in the document.** They are read from `valueFrom.env` or `valueFrom.file` at run time.
- **Files.** `fromFile` and `fromDir` are resolved relative to the document, except the `content.fromFile` of a
  template read by `fromDir`, which is relative to that template's file (several documents can share one directory
  of templates). Use `as: dataUri` for images, and `as: interpolated` for a text whose
  `${name}` are replaced from `spec.variables` like in the document.
- **One document.** A file holds a single `LogtoConfig`; a stream of several documents is refused.

## SMTP through an internal relay

The SMTP connector can require STARTTLS and verify a relay whose certificate is signed by a private CA:

```yaml
spec:
  connectors:
    smtp:
      connectorId: simple-mail-transfer-protocol
      smtp:
        host: relay.mail.svc
        port: 587
        requireTLS: true                              # refuse a server that does not upgrade with STARTTLS
        tls:
          ca: {valueFrom: {file: relay-ca.crt}}        # PEM; operator: {configMapKeyRef: {name: relay-ca, key: ca.crt}}
          servername: relay.example.test               # the name the certificate carries, when it is not the host
        # auth, fromEmail, templates as usual
```

- `requireTLS` is always sent, like `ignoreTLS`, so turning it off reaches Logto; the two are exclusive.
- `tls` is the declared one whole: an option set on it in Logto (by hand, `rejectUnauthorized: false` included) is
  replaced, and removing `tls` from the document removes it from Logto. The server certificate is always verified;
  the document cannot turn verification off.
- `tls.ca` is a value source like `auth.user`: written in the document (`value`), or read from `env`, `file`, a
  Secret or, with the operator, a ConfigMap. A rotated CA is drift.

## E-mails written by your own service

With the `http-email` connector, Logto writes no e-mail: it posts each one to a service, which writes it and sends it.

```yaml
spec:
  connectors:
    mail:
      id: example-http                               # not the id of the connector it replaces
      connectorId: http-email
      http:
        endpoint: http://mailer.mail.svc/emails
        authorization: {valueFrom: {env: MAILER_AUTHORIZATION}}   # operator: {secretKeyRef: {name: mailer, key: authorization}}
```

- Logto posts `{"to", "type", "payload"}` as JSON, plus `ip` when it knows it. `type` is a usage type (`SignIn`,
  `Register`, ...) and `payload` holds the `code` or the `link`. An answer that is not a success is an error for the
  person who asked for the code.
- `authorization` is the **whole** value of the header, `Bearer ` included, sent as it is. It is a secret: masked in
  plans, never read from a ConfigMap. Taken out of the document, it is removed from Logto.
- **Logto holds one e-mail connector.** Creating one deletes the other, whatever its factory, in the same transaction:
  going from SMTP to HTTP, or back, leaves no moment without a connector. The plan shows a `replaces` line, and
  `prune.keep` does not prevent it. A document that declares two e-mail connectors is refused.

## Sign-in settings, Google and CAPTCHA

`spec.signInExperience` owns only the keys it declares. Besides the look (`color`, `branding`, `customCss`,
`languageInfo`) and the identifiers (`signUp`, `signIn`), it takes:

| Key | Notes |
| --- | --- |
| `signInMode` | `SignIn` closes sign-up |
| `signUpProfileFields` | names of custom profile fields, in order |
| `termsOfUseUrl`, `privacyPolicyUrl`, `agreeToTermsPolicy` | |
| `passwordPolicy` | `length`, `characterTypes`, `rejects`; what a part leaves out is what Logto holds, else Logto's default |
| `mfa` | `factors`, `policy`, `organizationRequiredMfaPolicy`; write `PromptAtSignInAndSignUp` for the old `UserControlled`, which Logto stores under that name |
| `trustedDevice`, `passkeySignIn` | |
| `forgotPasswordMethods` | `EmailVerificationCode` needs an e-mail connector |
| `singleSignOnEnabled` | the switch only: enterprise SSO connectors are never read nor written |
| `socialSignIn`, `socialSignInConnectorTargets` | targets of social connectors, in order (`google`) |
| `captchaPolicy` | needs a provider |

A declared list is exact, and an empty one clears what Logto holds. The plan refuses a target, a profile field or a
CAPTCHA that neither the document nor Logto has: Logto itself drops the first two without a word, and turns the third on
with nobody to serve it.

```yaml
spec:
  connectors:
    google:
      id: google
      connectorId: google-universal
      google:
        clientId: {valueFrom: {env: GOOGLE_CLIENT_ID}}
        clientSecret: {valueFrom: {env: GOOGLE_CLIENT_SECRET}}
        scope: openid profile email          # omitted: left as Logto has it
  captchaProvider:
    cap:                                     # a self-hosted Cap server, the supported provider
      endpoint: https://cap.example.test
      siteKey: {value: example}              # or valueFrom, a ConfigMap included
      secretKey: {valueFrom: {env: CAP_SECRET_KEY}}
  signInExperience:
    socialSignInConnectorTargets: [google]
    captchaPolicy: {enabled: true}
```

A social connector is never pruned: people sign in with it. The CAPTCHA provider is never deleted; without a
`captchaProvider` block it is not managed at all.

## Credentials: the first M2M application

The tool authenticates as a machine-to-machine application that holds Logto's `Logto Management API access` role.
Logto cannot create that first application through its API, so it is a one-time step per Logto instance:

- **Dedicated application** (recommended). In the Logto console, create a machine-to-machine application and give
  it the `Logto Management API access` role. Its id and secret become `LOGTO_CLIENT_ID` and `LOGTO_CLIENT_SECRET`.
  Leave `tokenEndpoint` unset.
- **`m-default` route.** Logto's built-in admin-tenant application `m-default` can call the default tenant's
  Management API. Its secret is in Logto's database
  (`select secret from applications where id = 'm-default'`), read once. It gets its token at the console
  endpoint: set `tokenEndpoint` to it.

## Commands

| Command | Does | Exit codes |
| --- | --- | --- |
| `logtoctl render -f FILE` | prints the document as it will be applied (files inlined, variables applied and dropped, a literal `${` written `$${`): what an operator object is made of | 0, 1 |
| `logtoctl plan -f FILE` | prints what `apply` would do; writes nothing | 0, 1 |
| `logtoctl check -f FILE` | like `plan`, and exits 2 when Logto differs from the document | 0, 1, 2 |
| `logtoctl apply -f FILE` | reconciles; prints the plan it ran on stderr and the identifiers on stdout | 0, 1, 3 |

`-f -` reads the document on stdin; its `fromFile` and `fromDir` are then relative to the working directory. A
document assembled by kustomize (a base and one overlay per environment) is rendered, and checked, in one line:

```bash
kubectl kustomize overlays/staging | logtoctl render -f - > rendered/staging/logto.yaml
```

An `apply` publishes the identifiers Logto generates (`applications.<key>.id`, `resources.<key>.indicator`)
on stdout, as `name=value` lines or, with `--outputs json`, as JSON. The secrets it publishes (an
M2M application with `secret: {publish: true}`) are never printed; they go to:

- `--secrets-out FILE`: JSON, created with mode 0600, also forced on an existing file;
- `--secrets-fd N`: JSON written to an inherited descriptor, e.g. `--secrets-fd 3 3>secrets.json`;
- stdout, only with `--print-secrets`, which you should avoid.

An apply that publishes secrets without writing them anywhere exits 3.

An apply that stops on an error says what it did: how many changes were applied, which one failed and how many
were never run. Nothing is rolled back: run `apply` again once the cause is fixed, it starts from what Logto holds.
When the failure is transient (Logto overloaded, failing or unreachable), the message says a later apply may
succeed.

## Webhooks, tokens and the account center

```yaml
spec:
  webhooks:
    app:
      name: Example App                       # what a webhook is matched by
      url: https://app.example.test/hooks/logto
      events: [PostResetPassword, User.Data.Updated]
      signingKey: {publish: true}             # secret output webhooks.app.signingKey
  jwtCustomizer:
    accessToken:                              # the tokens of people; clientCredentials: those of machines
      script: {fromFile: access-token.js}
      environmentVariables: {MODE: strict}    # not secrets: the console shows them
  idToken:
    extendedClaims: [roles, organizations]    # exactly these
  accountCenter:
    enabled: true
    fields: {name: Edit, email: ReadOnly}     # an omitted field is left as Logto has it
    webauthnRelatedOrigins: ["https://app.example.test"]
```

- **Webhooks.** Logto generates the signing key; it is published like an M2M secret and never rotated, an adopted
  webhook keeps its own. Custom headers are not managed: they stay as Logto has them. An undeclared webhook is deleted
  only with `spec.prune.webhooks`.
- **Token scripts.** An application may keep data of its own in a script's environment variables: the document owns
  only the ones it declares. A document that declares none never sends any, so nothing written meanwhile can be lost.
- An absent block is not managed at all.

An application people sign in to can be restricted to the holders of global User roles:

```yaml
  applications:
    admin:
      name: Example Admin
      type: SPA
      accessControl: {enabled: true, roles: [{name: platform_admin}]}
```

`roles` is exact; omitted, the roles are left as Logto has them, like the rules by user or by organization, which
the document cannot declare. A role that lets people in is never pruned.

## E-mails and phrases by language

```yaml
spec:
  emailTemplates:
    fromDir: emails                 # one JSON per template: languageTag, templateType, subject, contentType, content
  customPhrases:
    fr: {fromFile: phrases/fr.json} # the tree of phrases, as Logto nests them
```

- **E-mail templates** are matched by language and type, and Logto prefers them to the ones of the SMTP connector. A
  template the document does not declare is left alone.
- **Phrases**: a declared language holds exactly the declared phrases, and one taken out of the document goes back to
  Logto's own words. A language the document does not declare is left alone.

## Third-party applications

An application declared with `isThirdParty: true` (Native, SPA or Traditional) shows its users a consent screen, and
its tokens are capped to the scopes that screen may grant. `consentScopes` lists them: `resources` are scopes of the
resources declared in `spec.resources`, `user` are Logto's user scopes (`profile`, `email`, ...;
`urn:logto:scope:personal_access_tokens` needs Logto 1.46). Organization scopes are not managed yet.

```yaml
  applications:
    connector:
      name: Example Connector
      type: Traditional
      isThirdParty: true
      consentScopes:
        resources: [{resource: app, scope: "event:read"}]
        user: [profile, email]
```

`isThirdParty` is create-only in Logto: an existing application with another value is refused at plan time.
`consentScopes` on an application that is not third-party is refused by the document rules.

## Client ID Metadata Documents (CIMD)

Logto 1.44 and later can let a client identify itself by the URL of a metadata document (a CIMD client) instead of
being registered. `spec.cimd` turns it on for the tenant and sets the ceiling of what the consent screen of such a
client may grant. It is a tenant setting, not an application: there is one, and an absent `cimd` block is not managed
at all (nothing is read, nothing is written).

```yaml
  cimd:
    enabled: true                              # required when the block is present
    addConsentPromptForOfflineAccess: false    # optional (Logto: experimental); omitted, left as Logto has it
    consentScopes:                             # the same lists as an application's; a declared list is exact
      resources: [{resource: app, scope: "event:read"}]
      user: [profile, email]
```

`consentScopes` follows the rules of the application's: `resources` name scopes declared in `spec.resources`, `user`
are Logto's user scopes, an omitted list leaves what Logto holds, an empty one removes them all, and organization
scopes are not managed yet.

Logto refuses to change the CIMD configuration (it answers 422) while its outbound SSRF protection is disabled
(`SSRF_PROTECTION_DISABLED`, `OIDC_PROVIDER_SSRF_PROTECTION_DISABLED`) or restricted by an allowlist
(`SSRF_ALLOWED_ADDRESSES`), because CIMD makes Logto fetch URLs a client chooses. The tool reports that refusal with its
cause and does not work around it: change the Logto instance, not the document.

## What the tool never does

- It never deletes an object that the document does not declare, unless that kind's `spec.prune` switch is set.
  Even then it never prunes Logto's own Management API resource, a global role holding one of its scopes,
  a role the document grants, or what `spec.prune.keep` lists (by name; a resource also by indicator, a connector by id).
- It never recreates an application: applications are matched by name, and their type and `isThirdParty` cannot
  change (Logto sets both at creation: the plan refuses a difference).
- It manages an application's consent scopes only when `consentScopes` lists are declared; a declared list is exact
  (the application holds those scopes and no other of its kind), an omitted one leaves what Logto holds.
- It manages the CIMD consent scopes the same way: only the lists the document declares, each exact.
- It never rotates a secret, and never sends a user a password.
- It never revokes a role an application or a user holds; it only grants the declared ones. A role granted by
  name is either declared in `spec.roles` (created in the same run if needed) or must already exist in Logto.
- It never changes a global role's type. A role's scopes are managed only when its `scopes` are declared; then it
  holds exactly those, except that a scope of Logto's Management API is never taken away (the plan refuses).
- It never drops what Logto holds next to a declared value: when it must send a whole object (a connector's
  config, a part of the sign-in experience), the fields it does not manage are sent back as Logto has them.
