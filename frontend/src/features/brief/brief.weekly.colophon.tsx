// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../../i18n";
import { useUrlParams } from "../../lib/urlstate";
import { useReportOf } from "./brief.glance";
import { paramsFor } from "./brief.view";
import { EditionColophon } from "./home.colophon";

/**
 * The paper's foot, as the Daily's: where this edition ends and the Daily goes
 * on, then when the week was frozen and by what rule.
 */
export function WeeklyColophon({
  at,
  weekStart,
  rule,
  narrated = false,
}: Readonly<{
  at: string;
  weekStart: string;
  /** How the edition was put together, in one phrase. */
  rule: string;
  /** Margince wrote a summary into it. */
  narrated?: boolean;
}>) {
  const t = useT();
  const [params, setParams] = useUrlParams();
  const edition = useReportOf(at, weekStart, new Date());
  return (
    <EditionColophon
      end={t("brief.weekly.colophon.end")}
      verb={{
        label: t("home.daily.name"),
        onPress: () => setParams(paramsFor({ view: "morning" }, params)),
      }}
      imprint={[
        edition,
        rule,
        ...(narrated ? [t("brief.weekly.colophon.narrated")] : []),
      ]}
    />
  );
}
