// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { ContactCaseReview } from "../../components/contactcase";
import { Button, Card } from "../../design-system/atoms";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { WorklistItem } from "./worklist.queries";
import "./worklist.pair.css";
import { listFormat } from "../../format/formatters";

type AttentionContactCase = components["schemas"]["AttentionContactCase"];

function ownersKey(contactCase: AttentionContactCase): MessageKey {
  return contactCase.owners.length === 0
    ? "worklist.contactCase.unowned"
    : "worklist.contactCase.owners";
}

// The owners list says who the case belongs to, and some of them may hold
// only a read seat. So the authority line speaks of the reader alone.
function authorityKey(contactCase: AttentionContactCase): MessageKey {
  if (contactCase.can_merge) return "worklist.contactCase.yours";
  return contactCase.too_large
    ? "contactCase.notAllowed.tooLarge"
    : "worklist.contactCase.notYours";
}

/**
 * A group of contacts that may be duplicates, whole: who they are and whose they
 * are. The way into the review, where the decision is made, stands with them.
 */
export function ContactCaseDecision({
  item,
}: Readonly<{ item: WorklistItem }>) {
  return (
    <>
      <ContactCaseMembers item={item} />
      <div className="worklist-pair-actions">
        <ContactCaseVerb item={item} />
      </div>
    </>
  );
}

/** The members and their owners, which the row says and one line cannot hold. */
export function ContactCaseMembers({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const { locale } = useLocale();
  const contactCase = item.contact_case;
  if (!contactCase) return null;
  const names = listFormat(locale, {
    style: "long",
    type: "conjunction",
  }).format(contactCase.owners);
  return (
    <div className="worklist-pair-review" data-testid="contact-case-row">
      <ul className="worklist-pair-cards">
        {contactCase.members.map((member) => (
          <Card as="li" inset key={member.id} className="worklist-pair-card">
            <span>{member.label}</span>
            {member.detail && (
              <span className="t-caption">{member.detail}</span>
            )}
          </Card>
        ))}
      </ul>
      <p className="t-caption worklist-pair-steward">
        {t(ownersKey(contactCase), { names })} {t(authorityKey(contactCase))}
      </p>
    </div>
  );
}

export function ContactCaseVerb({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const contactCase = item.contact_case;
  if (!contactCase) return null;
  return (
    <>
      <Button
        action="review"
        variant={contactCase.can_merge ? "primary" : "ghost"}
        onClick={() => setOpen(true)}
      >
        {t("worklist.contactCase.review")}
      </Button>
      <ContactCaseReview
        contactId={contactCase.anchor_id}
        chosen={false}
        open={open}
        onClose={() => setOpen(false)}
      />
    </>
  );
}
