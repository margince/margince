// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Heading } from "../../design-system/heading";
import { Panel, PanelBody } from "../../design-system/panel";
import { useT } from "../../i18n";

// The pane draws the reason as its first section; elsewhere it is a card.
export function WhyFrame({
  plain,
  children,
}: Readonly<{ plain: boolean; children: ReactNode }>) {
  const t = useT();
  const headingId = useId();
  if (plain) {
    return (
      <section className="worklist-why-plain" aria-labelledby={headingId}>
        <Heading size="medium" as="h3" id={headingId}>
          {t("worklist.why.title")}
        </Heading>
        {children}
      </section>
    );
  }
  return (
    <Panel title={t("worklist.why.title")} tone="accent">
      <PanelBody>{children}</PanelBody>
    </Panel>
  );
}
