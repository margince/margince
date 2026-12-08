// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { MailPlus } from "lucide-react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { dealRoleLabel } from "../lib/recordlabels";
import { IconAction } from "./iconaction";
import type { BoardDeal } from "./pipelineboard";

/**
 * The one contact a rep reaches on this deal, under a hairline. It shows the
 * name, how many more sit on the committee, the role and the mail verb. A deal
 * with nobody seated draws no line.
 */
export function DealCardContact({
  deal,
  onEmail,
}: Readonly<{ deal: BoardDeal; onEmail?: () => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  const contact = deal.mainContact;
  if (!contact) {
    return null;
  }
  const role = contact.role ? dealRoleLabel(contact.role, t) : "";
  return (
    <span className="deal-contact">
      <span className="deal-contact-text">
        <span className="deal-contact-name">{contact.name}</span>
        {contact.others > 0 && (
          <span className="deal-contact-more">
            {" "}
            {/* "+2" for the eye, the words for a screen reader: a bare plus
                sign reads as arithmetic. */}
            <span aria-hidden="true">
              +{formatNumber(contact.others, locale)}
            </span>
            <span className="sr-only">
              {plural("deal.card.moreContacts", contact.others, {
                count: formatNumber(contact.others, locale),
              })}
            </span>
          </span>
        )}
        {role && <span> · {role}</span>}
      </span>
      {onEmail && (
        <span className="deal-actions">
          <IconAction
            inline
            variant="ghost"
            label={t("deal.card.email", { name: deal.name })}
            // Not the bare envelope: the mail line above draws that glyph for
            // mail RECEIVED, and one glyph for two things is a wrong press.
            icon={<MailPlus aria-hidden="true" />}
            onClick={onEmail}
          />
        </span>
      )}
    </span>
  );
}
