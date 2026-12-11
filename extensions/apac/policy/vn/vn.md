---
jurisdiction: vn
version: 5
created: 2026-09-04
source-checked: 2026-12-09
instruments:
  - name: Decree 91/2020/ND-CP
    effective: 2020-10-01
    source-url: https://vanban.chinhphu.vn/default.aspx?pageid=27160&docid=200773
    text-url: https://datafiles.chinhphu.vn/cpp/files/vbpq/2020/08/91.signed.pdf
    text-version: as-published
    text-digest: ab6f13f2043449cc97646bad8535adfa8506f591bb158e9f6e06a6ba80e86647
    text-fetched: 2026-12-09
  - name: Law 91/2025/QH15
    effective: 2026-01-01
    source-url: https://congbaocdn.chinhphu.vn/CongBaoCP/VanBan/2025/6/45578/57730-1-2025971-97291-2025-qh15.pdf
    text-version: as-published
    text-digest: 226dd6da66a6eea348e04db0f8c496d884021b730298991c6f6683720a0dfa2e
    text-fetched: 2026-12-09
  - name: Decree 356/2025/ND-CP
    effective: 2026-01-01
    source-url: https://datafiles.chinhphu.vn/cpp/files/vbpq/2026/01/356-nd.signed.pdf
    text-version: as-published
    text-digest: 5b36a060c22db1df6c32b8c66da63b0c36571a1f7fa01765e719baac215b6c12
    text-fetched: 2026-12-09
  - name: "Advertising Law 16/2012/QH13, as amended by Law 75/2025/QH15"
    effective: 2013-01-01
    source-url: https://vanban.chinhphu.vn/default.aspx?pageid=27160&docid=163008
    text-url: https://congbaocdn.chinhphu.vn/CongBaoCP/VanBan/2025/8/45976/58538-1-20251243-124488-vbhn-vpqh.pdf
    text-version: as-published
    text-digest: 3e99b0c3b679f94177f7612ab7cab0e7d0088fadd49a3b05729e17bc1ca96676
    text-fetched: 2026-12-09
reply-window: 8760h
deal-follow-up-window: 4368h
marketing-exceptions: []
consent-only: true
disclosures:
  - kind: controller_identity
  - kind: privacy_contact
  - kind: objection_route
    marketing-only: true
    means: [web, email, phone]
  - kind: advertiser_contact
    marketing-only: true
refusal-section-last: true
claims-need-proof:
  - nhất
  - duy nhất
  - tốt nhất
  - số một
  - số 1
  - hàng đầu
  - best
  - no. 1
  - number one
  - leading
  - the only
  - unique
foreign-advertiser-needs-local-agency: true
subject-prefix: "[QC]"
frequency-cap:
  messages: 3
  window: 24h
opt-out-acknowledgement: true
opt-out-acknowledgement-within: 1h
opt-out-acknowledgement-utc-offset: 7h
opt-out-records-keep: 8784h
data-protection-follows-recipient: true
disclosure-language: vi
no-legitimate-interests: true
consent-confirmation-needs-request: true
consent-request-first-for: [marketing, phone_outreach]
fixtures:
  - finding: claim_without_proof
    triggers: vn/fixtures/claim-without-proof.md
    clears: vn/fixtures/claim-with-proof.md
  - finding: claim_without_proof
    triggers: vn/fixtures/number-one-without-proof.md
    clears: vn/fixtures/number-one-with-proof.md
  - finding: advertising_language_first
    triggers: vn/fixtures/english-first.md
    clears: vn/fixtures/claim-with-proof.md
  - finding: foreign_advertiser
    triggers: vn/fixtures/sent-from-abroad.md
    clears: vn/fixtures/claim-with-proof.md
  - finding: subject_prefix
    triggers: vn/fixtures/unlabelled-subject.md
    clears: vn/fixtures/claim-with-proof.md
  - finding: objection_route
    triggers: vn/fixtures/refusal-without-phone.md
    clears: vn/fixtures/claim-with-proof.md
  - finding: advertiser_contact
    triggers: vn/fixtures/no-advertiser-contact.md
    clears: vn/fixtures/claim-with-proof.md
  - finding: privacy_contact
    triggers: vn/fixtures/invoice-from-abroad-without-privacy-contact.md
    clears: vn/fixtures/invoice-from-abroad.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 28(3)"
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 28(3)"
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 28(3)"
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 28(3)"
  - code: consent_withdrawn
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 10"
  - code: marketing_objection
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 28(5)"
  - code: opted_out_after_request
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 28(5)"
  - code: lawful_basis_unconfirmed
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 9"
  - code: no_compatible_evidence
    territorial-test: any_sender
    instrument: "Law 91/2025/QH15"
    provision: "Art. 9"
  - code: frequency_cap_reached
    territorial-test: any_sender
    instrument: "Decree 91/2020/ND-CP"
    provision: "Art. 13(5)"
  - code: subject_label_missing
    territorial-test: any_sender
    instrument: "Decree 91/2020/ND-CP"
    provision: "Art. 18(2)"
  - code: subject_prefix
    territorial-test: any_sender
    instrument: "Decree 91/2020/ND-CP"
    provision: "Art. 18(2)"
  - code: advertiser_contact
    territorial-test: any_sender
    instrument: "Decree 91/2020/ND-CP"
    provision: "Art. 19"
  - code: objection_route
    territorial-test: any_sender
    instrument: "Decree 91/2020/ND-CP"
    provision: "Art. 20(1)"
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Decree 91/2020/ND-CP"
    provision: "Art. 20(1)"
  - code: claim_without_proof
    territorial-test: any_sender
    instrument: "Advertising Law 16/2012/QH13, as amended by Law 75/2025/QH15"
    provision: "Art. 8(11)"
  - code: foreign_advertiser
    territorial-test: sender_elsewhere
    instrument: "Advertising Law 16/2012/QH13, as amended by Law 75/2025/QH15"
    provision: "Art. 39(2)"
---

# What Vietnamese law requires of an outbound message

This layer states the rules as data. The core engine applies them, and nothing here decides a send.

## The instruments

Decree 91/2020/ND-CP is the source of every advertising-email duty below: the daily ceiling, the
`[QC]` label, the advertiser's identity and the acknowledged opt-out.

Law 91/2025/QH15 and Decree 356/2025/ND-CP govern personal data protection. Both took effect on
1 January 2026, and neither amends the 2020 decree. They are listed because a Vietnamese recipient
of advertising email is a data subject under them. Whether they add an outbound-messaging duty this
layer does not state is a question for a Vietnamese lawyer.

The instruments are stated for the reader of a decision. The engine applies the keys below, never
an instrument.

## The version

Version 2 stated the 2025 instruments. Version 3 applied them: the data-protection rules follow the
recipient, no use rests on legitimate interests, and the receipt is due at once in Vietnam time.
Version 4 added that a consent mail answers the recipient's own request. Version 5 asks for three
refusal means, ends advertising with the refusal section, and flags claims that need a proof.

## No marketing exception

Decree 91/2020/ND-CP Art. 10 allows advertising email only with the recipient's prior consent. It
grants no route that a sale opens, so `marketing-exceptions` is stated and empty. Evidence of a
German sale authorizes nothing here. `consent-only` adds that no exception a sender or an admin
records takes the place of consent.

## Disclosures

- Art. 19: an advertising message names the advertiser and a way to reach them
  (`advertiser_contact`).
- Art. 20.2: the recipient can refuse by web, email and phone, so the objection route names all
  three means.
- GDPR-style controller duties (`controller_identity`, `privacy_contact`) apply to every message.

Advertising ends with the refusal section (`refusal-section-last`) and is written in Vietnamese
first (`disclosure-language`).

## Content

Law on Advertising Art. 8.11 and Circular 12/2026/TT-BVHTTDL Art. 3 allow a claim of a leading,
unique or absolute position only with a listed proof in the mail. Art. 3.1 reaches such a claim in
any language, so the English forms are listed too. "nhất" alone also catches the forms built on it.
The list has "the only" and not "only", because a bare "only" limits far more often than it ranks.

Law on Advertising Art. 39.2: a foreign advertiser goes through a Vietnamese advertising business.
The customer is the advertiser.

## Label, ceiling and receipt

- Art. 18: an advertising subject carries the label `[QC]`.
- Art. 13.5: at most three advertising messages to one address in 24 hours. The engine counts
  messages the recipient received.
- Art. 20: a refusal is acknowledged at once. The receipt states when the refusal arrived and when
  sending stopped, in Vietnam time (UTC+7). One hour is when an unsent receipt raises an alarm.
- Art. 11.7: registrations, refusals and receipts are kept at least one year. 8784 hours is 366
  days, which holds across a leap year.

## Consent requests

Decree 91/2020/ND-CP Art. 11.2: a consent request the recipient did not ask for is itself an
unsolicited message. It governs advertising, so only the advertising purpose classes need the
request first. Law 91/2025/QH15 Art. 9 and 11.1 need consent before collection, and the law has no
legitimate-interest basis. Art. 1.2(c) reaches a foreign controller that processes a Vietnamese
citizen's data, so the data-protection duties follow the recipient.
