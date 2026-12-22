// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DealSummary } from "../../components/dealsummary";
import { EntityRef } from "../../components/entityref";
import { Panel, PanelBody } from "../../design-system/panel";
import { useT } from "../../i18n";
import { useDeal } from "../../lib/dealread";

/** The deal a row is about: what it is worth, where it stands, when it closes. */
export function DealPanel({
  id,
  label,
}: Readonly<{ id: string; label?: string }>) {
  const t = useT();
  const read = useDeal(id);
  const name = read.data?.name ?? label;
  return (
    <Panel
      title={
        name ? (
          <EntityRef kind="deal" id={id} name={name} />
        ) : (
          t("worklist.pane.deal")
        )
      }
    >
      <PanelBody>
        <DealSummary id={id} />
      </PanelBody>
    </Panel>
  );
}
