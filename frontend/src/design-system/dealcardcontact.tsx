// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { MailPlus } from "lucide-react";
import { formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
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
            {t("deal.card.moreContacts", {
              count: formatNumber(contact.others, locale),
            })}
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
