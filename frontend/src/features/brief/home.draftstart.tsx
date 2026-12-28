// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import type { HomeDealRow } from "../../lib/homedeals";
import { subjectHref } from "../../lib/worklistcopy";

/**
 * Before a mail exists: whom it goes to, and the two ways to begin it. Only
 * "Draft email" asks the model for a text; "Write it myself" opens it empty.
 */
export function DraftStart({
  deal,
  onStart,
}: Readonly<{ deal: HomeDealRow; onStart: (generate: boolean) => void }>) {
  const t = useT();
  const name = deal.contact?.name;
  return (
    <div className="home-draft-start">
      {name && (
        <p className="home-draft-to t-caption">
          {t("daily.draft.to", { name })}
        </p>
      )}
      <div className="home-draft-go">
        <Button
          variant="primary"
          className="home-main"
          onClick={() => onStart(true)}
        >
          {t("daily.draft.start")}
        </Button>
        <Button variant="ghost" onClick={() => onStart(false)}>
          {t("daily.draft.self")}
        </Button>
      </div>
    </div>
  );
}

/** The softer signal the buyer gave, said once and linked to its message. */
export function SoftSignalLine({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const soft = row.soft_signal;
  if (!soft) return null;
  const text = t(`home.soft.${soft.kind}`);
  const href = subjectHref({ subject: soft.ref });
  return <div>{href ? <AppLink href={href}>{text}</AppLink> : text}</div>;
}
