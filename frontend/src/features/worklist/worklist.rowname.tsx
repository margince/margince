// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { GeneratedText } from "../../design-system/generatedtext";
import { Voice } from "../../design-system/voice";
import { useT } from "../../i18n";
import { displayedTitle } from "../../lib/systemdisplay";
import { titleByMargince } from "../../lib/worklistvoice";

export function RowName({
  title,
  item,
  href,
  open,
  unavailable,
}: Readonly<{
  title: string;
  item?: components["schemas"]["WorklistItem"];
  href?: string;
  open?: () => void;
  unavailable?: boolean;
}>) {
  const t = useT();
  const original = item && displayedTitle(item);
  // A task's own words and the record after them ("Send the offer · Alice"):
  // the record's name stays outside the bubble.
  const said = (subject: string, rest = "") => (
    <>
      <Voice inline>{subject}</Voice>
      {rest && <span className="worklist-row-rest">{rest}</span>}
    </>
  );
  const text =
    item?.source === "task" ? (
      <GeneratedText
        activityId={item.id}
        display={item.system_display}
        inline
        renderText={(translated) =>
          original && title.startsWith(original)
            ? said(translated, title.slice(original.length))
            : said(title)
        }
      >
        {original && title.startsWith(original)
          ? said(original, title.slice(original.length))
          : said(title)}
      </GeneratedText>
    ) : !item || titleByMargince(item, title) ? (
      said(title)
    ) : (
      title
    );
  const name = open ? (
    <Button
      variant="link"
      align="start"
      className="btn-valuelabel"
      aria-haspopup="dialog"
      onClick={open}
    >
      {text}
    </Button>
  ) : href ? (
    <AppLink className="entity-link" href={href}>
      {text}
    </AppLink>
  ) : (
    <span>{text}</span>
  );
  return (
    <>
      {name}
      {unavailable && (
        <>
          {" "}
          · <span className="t-caption">{t("worklist.sourceUnavailable")}</span>
        </>
      )}
    </>
  );
}
