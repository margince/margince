# CRA essential requirements and evidence

Margince has source evidence for security controls, with release qualification still open.
The declaration stays a draft until the applicable requirements have evidence for the identified release.
The [technical documentation](technical-documentation.md) owns that release record and its risk assessment.

Legal baseline: [Regulation (EU) 2024/2847, Annex I](https://eur-lex.europa.eu/eli/reg/2024/2847/oj/eng),
English Official Journal text of 20 November 2024, checked on 26 November 2026.
The [Publications Office copy](https://op.europa.eu/o/opportal-service/download-handler?format=PDF&identifier=21b7d4eb-a6e2-11ef-85f0-01aa75ed71a1&language=en&productionSystem=cellar)
places Annex I on pages 68–69. Requirement labels below follow that text.

## Reading the evidence

**Source** means an implementation or policy exists for the stated part of the requirement.
**Applicable** means the requirement applies to Margince as a whole. **Not applied** names a part of a
requirement that a recorded decision leaves out, and links the reason and the compensating measures.
**Open** means the row has a missing decision, control or release report.
Every row still needs release qualification; a test source does not show that the test passed on a release.
No row claims a presumption of conformity from a harmonised standard.

The risk assessment must decide the applicability of each Part I point 2 requirement.
Where it excludes a requirement, it must record the reason and any other risk treatment.
Until that decision is recorded, a conditional requirement stays open.
The decisions for I.2(c) and I.2(l) are recorded under [Applicability decisions](#applicability-decisions).

## Applicability decisions

Lars, the product decision owner, made these decisions in
[#13593](https://github.com/margince/margince/issues/13593) and in the issues that each record names:

| Date | Decision | Rows it settles | Record |
| --- | --- | --- | --- |
| 30 November 2026 | Upgrades stay operator-driven; no automatic installation | I.2(c), II.7, and the notices in II.4 and II.8 | [Updates and support](#updates-and-support) |
| 30 November 2026 | The domain audit trail stays mandatory; an admin can switch off security monitoring | I.2(l) | [Logging choice](#logging-choice) |
| 30 November 2026 | The support period stays at five years from a date fixed in the declaration | Article 13(8) | [Support period](support-period.md#support-period-and-end-date) |
| 7 December 2026 | Credential changes and attempts at them are always recorded and kept; the admin switch covers sign-in history, the address and browser of a session, and the access-log request line | I.2(l) | [Logging choice](#logging-choice) |
| 7 December 2026 | The release notice reads a public, signed feed that the operator turns on and off | I.2(c), II.7 | [Updates and support](#updates-and-support) |
| 7 December 2026 | Before the end date, Gradion issues a new declaration with a new support period for the current release | Article 13(8) | [Support period](support-period.md#support-period-and-end-date) |

Legal counsel reviews the final wording of these decisions before Gradion Pte. Ltd. signs a declaration.
That review is still open, and no row below claims conformity.

## Part I product security

| Annex I | Requirement | Source evidence | Status and remaining evidence |
| --- | --- | --- | --- |
| I.1 | Security proportionate to risk | [Architecture](../../explanation/architecture.md), [authorisation](../../explanation/authorization.md) and the [risk assessment](technical-documentation.md) describe the product's boundaries. | Open: release-specific risk review and acceptance under [release evidence](#release-evidence). |
| I.2(a) | No known exploitable vulnerabilities | [CI](../../../.github/workflows/ci.yml) declares vulnerability and secret scans. | Open: retain results and findings disposition for the shipped dependencies and artifacts under [release evidence](#release-evidence). A scan configuration cannot establish the absence of exploitable vulnerabilities. |
| I.2(b) | Secure defaults and reset | [HTTP chassis](../../../backend/internal/platform/httpserver/chassis.go) sets browser security headers. [Header tests](../../../backend/internal/platform/httpserver/secureheaders_test.go) check them. [Key-vault construction](../../../backend/internal/platform/keyvault/local.go) rejects malformed keys. | Source for these defaults. Open: qualify the production configuration and the complete reset procedure under [reset and erasure](#reset-and-erasure). |
| I.2(c) | Security updates and user controls | [Tagged releases](../../../.github/workflows/release-tag.yml) distribute versioned artifacts. [Server upgrade instructions](../../how-to/install-on-a-server.md#upgrade-to-a-new-release) describe manual installation. | Applicable. Automatic installation: not applied, so its opt-out and postponement have nothing to act on, by the [decision on updates](#updates-and-support). Open: the in-app notice of a security release from the operator-enabled release feed ([#14427](https://github.com/margince/margince/issues/14427)), an advisory for every security fix ([#14428](https://github.com/margince/margince/issues/14428)) and release qualification. |
| I.2(d) | Access protection and reporting | [Login](../../../backend/internal/modules/identity/login.go) records failed attempts. [RBAC](../../../backend/internal/platform/auth/rbac.go) and [row visibility](../../../backend/internal/platform/auth/rowvisible.go) enforce access. [Integration tests](../../../backend/internal/compose/integration/recordaccess/authz_integration_test.go) check denials. | Source. Open: release tests and evidence that an operator can detect refused access under [release evidence](#release-evidence). |
| I.2(e) | Confidentiality | [Key vault](../../../backend/internal/platform/keyvault/local.go) encrypts stored secrets with authenticated encryption. [Cryptographic tests](../../../backend/internal/platform/keyvault/local_internal_test.go) check key and reference mismatch refusal. [SMTP submission](../../../backend/internal/platform/mailer/submission.go) requires TLS outside loopback. | Source for these paths. Open: verify TLS and storage protection across databases, objects, backups and external connections under [release evidence](#release-evidence). Secret encryption does not cover every stored record. |
| I.2(f) | Integrity and corruption reporting | [Authenticated secret storage](../../../backend/internal/platform/keyvault/local.go) detects altered ciphertext. [Audit tests](../../../backend/internal/compose/integration/recordaccess/authz_integration_test.go) check mutation attribution. | Source. Open: release evidence for artifact verification, corrupted inputs and operator-visible failure reporting under [release evidence](#release-evidence). |
| I.2(g) | Data minimisation | [Retention engine](../../../backend/internal/modules/privacy/retention.go) applies declared policies. [Erasure integration test](../../../backend/internal/compose/integration/erasure_audit_payloads_integration_test.go) checks copies in audit and outbox records. | Source. Open: assess captured fields, configured retention and external processing against intended use under [release evidence](#release-evidence). |
| I.2(h) | Availability and incident recovery | [HTTP body limits](../../../backend/internal/platform/httpserver/chassis.go), [server deadlines](../../../backend/cmd/api/serve.go) and [shared limiter tests](../../../backend/internal/platform/ratelimit/shared_integration_test.go) address bounded work. [Restore procedure](../../how-to/run-a-restore-drill.md) covers recovery. | Source. Open: keep abuse, dependency-outage and full restore results under [release evidence](#release-evidence). Recording a drill is separate from performing a successful restore. |
| I.2(i) | Limit harm to connected services | [Web pacing](../../../backend/internal/platform/webread/pacer.go) limits requests. [Shared rate-limit registry](../../../backend/internal/platform/ratelimit/registry.go) supports limits across replicas. | Source. Open: qualify retry, cancellation and provider-outage behaviour under [release evidence](#release-evidence). |
| I.2(j) | Limit exposed interfaces | [Architecture](../../explanation/architecture.md), [API contract](../../../backend/api/crm.yaml) and [operator endpoints](../../reference/operator-endpoints.md) identify the interfaces to assess. | Open: reconcile the shipped interface inventory with network exposure and the intended use under [release evidence](#release-evidence). |
| I.2(k) | Limit exploitation impact | [Browser headers](../../../backend/internal/platform/httpserver/chassis.go) restrict scripts and framing. [RBAC](../../../backend/internal/platform/auth/rbac.go) limits actions. [Authorisation tests](../../../backend/internal/compose/integration/recordaccess/authz_integration_test.go) exercise denied access. | Source. Open: assess process privileges and isolation of the final artifacts under [release evidence](#release-evidence). |
| I.2(l) | Security activity records and opt-out | [Request observation](../../../backend/internal/platform/httpserver/observe.go) and [audit reader tests](../../../backend/internal/compose/integration/auditlog_integration_test.go) cover recorded activity. | Applicable. The domain audit trail and credential changes are always recorded and outside the opt-out; an admin can switch off sign-in history, the address and browser of a session and the access-log request line, by the [logging decision](#logging-choice). Open: the switch ([#14429](https://github.com/margince/margince/issues/14429)) and evidence that the records cover relevant access and modifications. |
| I.2(m) | Permanent removal and secure transfer | [Eraser](../../../backend/internal/modules/privacy/eraser.go) supplies the shared subject-erasure path. [Erasure integration test](../../../backend/internal/compose/integration/erasure_audit_payloads_integration_test.go) checks historical payloads. | Source for subject erasure. Open: [reset and erasure](#reset-and-erasure) for all product data, settings, copies and secure transfer. |

## Part II vulnerability handling

| Annex I | Requirement | Source evidence | Status and remaining evidence |
| --- | --- | --- | --- |
| II.1 | Components, vulnerabilities and SBOM | [Release SBOM workflow](../../../.github/workflows/_release-sbom.yml) generates machine-readable source-tree inventories. [Lockfile census](../../../scripts/sbom-census.sh) checks npm coverage. | Source. Open: [release evidence](#release-evidence) must reconcile the inventory with every shipped artifact, including runtime and operating-system dependencies. |
| II.2 | Prompt fixes and separable updates | [Security policy](../../../SECURITY.md) defines handling, and [support policy](support-period.md) states the latest-release rule. | Policy source. Open: document whether security-only releases are technically feasible and retain remediation records under [updates and support](#updates-and-support). |
| II.3 | Regular security tests and reviews | [CI](../../../.github/workflows/ci.yml) declares security scans and test lanes. [RBAC integration tests](../../../backend/internal/compose/integration/recordaccess/authz_integration_test.go) exercise access controls. | Source. Open: retain actual reports and review findings for the release under [release evidence](#release-evidence). |
| II.4 | Publish fixed-vulnerability information | [Security policy](../../../SECURITY.md) uses public GitHub Security Advisories for disclosure. | Applicable. Policy source for reported vulnerabilities. Open: an advisory for every security fix, whatever its source ([#14428](https://github.com/margince/margince/issues/14428)). Release records must include affected versions, severity, impact and remediation, with a reason for any delayed publication under [release evidence](#release-evidence). |
| II.5 | Coordinated disclosure policy | [Security policy](../../../SECURITY.md) defines private reporting and coordinated publication. | Policy source. Open: retain evidence that reports follow the policy under [release evidence](#release-evidence). |
| II.6 | Reporting contact and component sharing | [Security policy](../../../SECURITY.md) provides a human contact and GitHub advisory route. | Policy source. Open: keep component-owner notifications and follow-through under [release evidence](#release-evidence). |
| II.7 | Secure and timely update distribution | [Release workflow](../../../.github/workflows/release-tag.yml) creates checksums and a separate signing job. [Server upgrade instructions](../../how-to/install-on-a-server.md#upgrade-to-a-new-release) describe installation. | Applicable. Automatic distribution and installation: not applied, by the [decision on updates](#updates-and-support). Open: verify the delivered update end to end, and the in-app notice from the operator-enabled release feed ([#14427](https://github.com/margince/margince/issues/14427)); an installation without outbound access gets no notice. |
| II.8 | Free prompt updates with advice | [Support policy](support-period.md) commits to free access to the latest release. [Security policy](../../../SECURITY.md) defines notices. | Applicable. Policy source. Open: the in-app notice ([#14427](https://github.com/margince/margince/issues/14427)), and verify upgrade access and retain publication and notification records under [updates and support](#updates-and-support). |

## Release evidence

Tracked in [#13592](https://github.com/margince/margince/issues/13592).

The release owner must attach the evidence to the release's technical documentation.
It covers risk acceptance, scan and test reports, artifact identities, dependency inventories, signatures and policy execution.
Reports must identify the revision, artifact digests, test environment, outcome and unresolved findings.
Access-control or cryptographic test sources alone do not qualify the finished product.

Article 14 reporting setup is tracked separately in [#11227](https://github.com/margince/margince/issues/11227).
It stays open independently of the conformity assessment.

## Updates and support

Decision: upgrades stay operator-driven. Margince ships no automatic installation of security updates,
so the opt-out and postponement controls of I.2(c) have nothing to act on. Owner: Lars. Date: 30 November 2026,
in [#13593](https://github.com/margince/margince/issues/13593).

Reason: the api applies database migrations when it starts, and a migration that has run is not undone by
older binaries ([operator security guide](../../how-to/run-margince-securely.md#receive-and-apply-security-updates)).
An unattended upgrade would run migrations on the operator's server before the operator has taken a backup or can check readiness.
The decision judges that risk to the operator's data larger than the risk of a security update that waits
for the operator. The operator controls the timing; the measures below make sure the operator knows.

Compensating measures, both still to build:

- an in-app notice to workspace admins when a security release is available, naming its severity:
  [#14427](https://github.com/margince/margince/issues/14427);
- a published security advisory for every security fix, whatever its source:
  [#14428](https://github.com/margince/margince/issues/14428).

Decision: the in-app notice learns of releases from a public, signed feed of releases and advisories.
The operator turns the feed on and can turn it off. The request for it carries nothing that identifies the
installation, such as an installation ID, its version or workspace data; the host of the feed still sees the
network address the request comes from. There is no feed that the operator supplies. Owner: Lars. Date: 7 December 2026,
in [#14427](https://github.com/margince/margince/issues/14427) and [#13593](https://github.com/margince/margince/issues/13593).

Reason: Margince runs on the operator's servers and sends no data to Gradion, and the notice must not change
that without the operator's choice. The signature lets the installation refuse a feed that someone changed on the way, so a forged feed cannot
hide a security release or announce a false one. A signature alone does not stop the replay of an older signed
feed, so the design in [#14427](https://github.com/margince/margince/issues/14427) must also show that the feed is current.

Residual risk: an installation without outbound access, or with the feed turned off, shows no notice.
Its operator learns of a security release only by subscribing to the releases and advisories of this repository,
as the [operator security guide](../../how-to/run-margince-securely.md#receive-and-apply-security-updates) says.
An operator who does not subscribe can run a release with a known vulnerability without knowing it.

Release mechanisms, support dates, older-release warnings and retention: [#13592](https://github.com/margince/margince/issues/13592).
The [support policy](support-period.md) governs fixes, free upgrades and the declared period.
The separation of security and feature updates (II.2) is still open.

## Logging choice

Decision: the audit trail of domain changes, `audit_log`, stays mandatory. Security monitoring that is not
that trail gets a control a workspace admin can switch off. Owner: Lars. Date: 30 November 2026,
in [#13593](https://github.com/margince/margince/issues/13593).

Reason: an audited domain change writes its `audit_log` row in the same transaction as the change
([write backbone](../../explanation/write-backbone.md)), so the change and its trail commit together. The trail is also how a workspace shows who changed
personal data, which the accountability duty of Article 5(2) GDPR asks for. Sign-in records and the IP address
of a session are personal data of the members, and a workspace can have reasons not to keep them.

Decision: credential changes are always recorded and stay outside the admin switch. They are a member's
password change and reset, a member's own second factor on and off, and an ended session. A wrong current
password is part of an attempted credential change and is always recorded too. These member credential entries are
to be kept with no window; until [#14429](https://github.com/margince/margince/issues/14429) lands, the code still deletes the
password-reset entries after 400 days. The switch covers sign-in history, the stored IP address and browser of a
session, and the request line of the access log. Owner: Lars. Date: 7 December 2026,
in [#14429](https://github.com/margince/margince/issues/14429) and [#13593](https://github.com/margince/margince/issues/13593).

Reason: without these records, an account takeover cannot be traced. Someone who takes over an account
changes its password or second factor and ends the owner's sessions, and these entries show when.

The switch is [#14429](https://github.com/margince/margince/issues/14429). The product has no such control yet.

| Activity | Stored in | Code | Side |
| --- | --- | --- | --- |
| Domain changes by a member or agent, with actor and the before and after images that apply | `audit_log` | [storekit](../../../backend/internal/platform/database/storekit/storekit.go) | Mandatory audit trail |
| An admin removes a member's second factor | `audit_log`, action `mfa_removed` | [member second factor](../../../backend/internal/modules/identity/membermfa.go) | Mandatory audit trail |
| Successful sign-in: password, second factor or SSO | `system_log`, action `login` | [login](../../../backend/internal/modules/identity/login.go), [second factor](../../../backend/internal/modules/identity/mfachallenge.go), [SSO](../../../backend/internal/modules/identity/federatedidentity.go) | Security monitoring, admin switch |
| Failed sign-in and lockout, with a hash of the address tried, keyed when the installation has a root key (password), or the provider and reason (SSO) | `system_log`, action `login` | [lockout](../../../backend/internal/modules/identity/lockout.go), [SSO](../../../backend/internal/modules/identity/ssologin.go) | Security monitoring, admin switch |
| Failed second factor at sign-in | `system_log`, action `mfa_challenge_failed` | [second factor](../../../backend/internal/modules/identity/mfachallenge.go) | Security monitoring, admin switch |
| Wrong current password when a member changes the password or turns on a second factor | `system_log`, actions `password_change_failed` and `mfa_enrol_failed` | [password change](../../../backend/internal/modules/identity/changepassword.go), [second factor](../../../backend/internal/modules/identity/mfa.go) | Always recorded, outside the admin switch |
| Credential changes: a member's password change, a reset request and the reset (also by the operator command), a member's own second factor on (which also ends the member's other sessions) and off, and a session ended by its member or by an admin | `system_log`, actions `password_changed`, `password_reset_requested`, `password_reset`, `mfa_enrolled`, `mfa_disabled`, `mfa_sessions_revoked` and `session_revoked` | [password change](../../../backend/internal/modules/identity/changepassword.go), [reset](../../../backend/internal/modules/identity/reset.go), [second factor](../../../backend/internal/modules/identity/mfa.go), [own sessions](../../../backend/internal/modules/identity/sessions.go), [member sessions](../../../backend/internal/modules/identity/usersessions.go) | Always recorded, outside the admin switch; `password_reset` and `password_reset_requested` still age out after 400 days, as below |
| IP address and browser of a session | `session.ip` and `session.user_agent`, kept after the session is revoked or expired, until a later session start deletes it, at most 200 rows each time | [session start](../../../backend/internal/modules/identity/sessiontoken.go), [removal](../../../backend/internal/modules/identity/expiredcredentialreap.go) | Security monitoring, admin switch |
| Request line: method, path, route, status and timings, with no address or user | process log output | [access log](../../../backend/internal/platform/httpserver/observe.go) | Security monitoring, admin switch. Today only the operator drops it, with `--log-level warn`, which also drops every other info line |

The product never reads `session.ip`; the session lists show only the browser.
Sign-in entries and password-reset entries of `system_log` age out after 400 days
([windows](../../../backend/internal/platform/database/storekit/systemlogprune.go)); the other entries above have no window.
A failed sign-in row whose address hash still waits for its key stays past 400 days, until the re-key pass reaches it.
By the decision above, the password-reset entries are to be kept like the other credential entries. Until
[#14429](https://github.com/margince/margince/issues/14429) changes that window, the code still deletes them after 400 days.

Three stored items are outside the split, because they do not record activity:

- the failed-sign-in counter and the lock on the account, which keep working when monitoring is off;
- the rate-limit counts per IP address, which expire with their window ([client address](../../../backend/internal/platform/httpserver/clientip.go));
- `consent_event.confirm_ip`, which proves a contact's consent.

## Reset and erasure

Release qualification is tracked in [#13592](https://github.com/margince/margince/issues/13592).

Qualify secure reset, final removal and data transfer on disposable demo data through the operator procedure.
Include database records, settings, object versions, exports, logs, replicas, backups and external credentials.
A subject-erasure test covers a smaller scope than permanent removal of the whole product.
