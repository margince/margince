// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Avatar } from "../design-system/avatar";
import { useT } from "../i18n";
import "./newcontact.css";

// No record exists yet, so no id keys the tone: this key draws the stone tone
// and holds it while the name is typed.
const UNSAVED_IDENTITY = "contact-new";

// The contact being typed, as their record will head it. It repeats the boxes
// below it, so it is hidden from a screen reader, which hears those once.
export function NewContactIdentity({
  name,
  title,
  company,
}: Readonly<{ name: string; title: string; company: string }>) {
  const t = useT();
  const named = name.trim();
  const line = [title.trim(), company.trim()].filter(Boolean).join(" · ");
  return (
    <div className="newcontact-identity" aria-hidden="true">
      <Avatar name={named} identity={UNSAVED_IDENTITY} size="md" />
      <div className="newcontact-identity-text">
        <p
          className="newcontact-identity-name"
          data-placeholder={named ? undefined : true}
        >
          {named || t("create.identityPlaceholder")}
        </p>
        {line && <p className="t-caption">{line}</p>}
      </div>
    </div>
  );
}
