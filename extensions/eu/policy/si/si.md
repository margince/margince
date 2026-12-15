---
jurisdiction: si
version: 1
created: 2026-11-19
instruments:
  - name: "Zakon o elektronskih komunikacijah (ZEKom-2)"
    provision: "226. člen"
    source-url: https://pisrs.si/pregledPredpisa?id=ZAKO8611
    text-version: current
fixtures:
  - finding: objection_route
    triggers: si/fixtures/advertising-without-objection-route.md
    clears: si/fixtures/advertising-with-objection-route.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Zakon o elektronskih komunikacijah (ZEKom-2)"
    provision: "226. člen, (1) odstavek"
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Zakon o elektronskih komunikacijah (ZEKom-2)"
    provision: "226. člen, (1) odstavek"
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Zakon o elektronskih komunikacijah (ZEKom-2)"
    provision: "226. člen, (1) odstavek"
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Zakon o elektronskih komunikacijah (ZEKom-2)"
    provision: "226. člen, (1) odstavek"
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Zakon o elektronskih komunikacijah (ZEKom-2)"
    provision: "226. člen, (5) odstavek"
---

# What Slovenian law requires of an outbound message

This layer sits on `regional/eu.md` and may only tighten it. It rests on the Electronic
Communications Act (Zakon o elektronskih komunikacijah, ZEKom-2), whose article on unsolicited
communications, art. 226, carries Art. 13 into Slovenian law.

## Advertising to a company

Art. 226(4) binds the consent rule to subscribers who are natural persons only. The engine cannot
tell a company's general address from an individual's own address, so this pack asks for consent
for every address. That is stricter than the law, and the core already applies it.

## The existing-customer exception

The national act keeps the four conditions of the EU layer, so this layer inherits the exception and
adds no key for it.

## Disclosures

The EU layer's disclosures apply.

## Where this layer takes the stricter reading

- Advertising to a legal person still needs consent here.

## Review

This layer is a draft. It states no `reviewed` or `reviewer`, so no citation is shown to a rep until
a legal review stamps it.
