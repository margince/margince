---
jurisdiction: lu
version: 1
created: 2026-11-19
source-checked: 2026-12-10
instruments:
  - name: "Loi du 30 mai 2005 concernant la protection de la vie privée dans le secteur des communications électroniques"
    provision: "art. 11"
    source-url: https://legilux.public.lu/eli/etat/leg/loi/2005/05/30/n4/consolide/20201225
    text-url: https://data.legilux.public.lu/filestore/eli/etat/leg/loi/2005/05/30/n4/consolide/20201225/fr/html/eli-etat-leg-loi-2005-05-30-n4-consolide-20201225-fr-html.html
    versions-url: "https://data.legilux.public.lu/sparqlendpoint?query=SELECT%20DISTINCT%20%3Fv%20WHERE%20%7B%20%3Fv%20%3Fp%20%3Fo%20.%20FILTER%28REGEX%28STR%28%3Fv%29%2C%20%22%5Ehttp%3A%2F%2Fdata.legilux.public.lu%2Feli%2Fetat%2Fleg%2Floi%2F2005%2F05%2F30%2Fn4%2Fconsolide%2F%5B0-9%5D%7B8%7D%24%22%29%29%20%7D%20ORDER%20BY%20%3Fv"
    text-digest: ecf2baa22299a864e3743c93b2d9b70ae1cf9b1822f74e044a3d51e3bdfcf096
    text-fetched: 2026-12-10
    versions-digest: 01ce36d035e5ee959a6534b8992ae330a085ef7529b7eabf336cf3d2ef961d01
fixtures:
  - finding: objection_route
    triggers: lu/fixtures/advertising-without-objection-route.md
    clears: lu/fixtures/advertising-with-objection-route.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Loi du 30 mai 2005 concernant la protection de la vie privée dans le secteur des communications électroniques"
    provision: "art. 11, paragraphe 1"
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Loi du 30 mai 2005 concernant la protection de la vie privée dans le secteur des communications électroniques"
    provision: "art. 11, paragraphe 1"
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Loi du 30 mai 2005 concernant la protection de la vie privée dans le secteur des communications électroniques"
    provision: "art. 11, paragraphe 1"
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Loi du 30 mai 2005 concernant la protection de la vie privée dans le secteur des communications électroniques"
    provision: "art. 11, paragraphe 1"
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Loi du 30 mai 2005 concernant la protection de la vie privée dans le secteur des communications électroniques"
    provision: "art. 11, paragraphe 4"
---

# What Luxembourg law requires of an outbound message

This layer sits on `regional/eu.md` and may only tighten it. It rests on art. 11 of the law of 30
May 2005 on privacy in electronic communications.

## Advertising to a company

The national rule covers legal persons as well as natural persons, so advertising to a company
address needs consent too. That is what the EU layer already applies.

## The existing-customer exception

Art. 11(2) keeps the four conditions of the EU layer. This layer inherits the exception and adds no
key for it.

## Disclosures

The EU layer's disclosures apply.

## Where this layer takes the stricter reading

- Whether art. 11 binds advertising to legal persons was not checked; consent is asked for every
  address.

## Review

This layer is a draft. It states no `reviewed` or `reviewer`, so no citation is shown to a rep until
a legal review stamps it.
