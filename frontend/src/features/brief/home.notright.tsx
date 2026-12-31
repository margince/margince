// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, OverflowMenu } from "../../design-system/atoms";
import { ChevronDown } from "../../design-system/icons";
import { WriteRefused } from "../../design-system/querystates";
import { type Translator, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import { homeDealsKey } from "../../lib/homedeals";
import { unwrap } from "../../lib/problem";
import { useSetAside } from "../../lib/setaside";
import "./home.signals.css";

type Reason = components["schemas"]["DismissDealMoveRequest"]["reason"];

/** The four reasons, in the order the menu offers them. */
export const NOT_RIGHT_REASONS = [
  "wrong_contact",
  "already_done",
  "too_early",
  "not_a_request",
] as const satisfies readonly NonNullable<Reason>[];

const REASON_WORD: Record<(typeof NOT_RIGHT_REASONS)[number], MessageKey> = {
  wrong_contact: "home.notRight.reason.wrong_contact",
  already_done: "home.notRight.reason.already_done",
  too_early: "home.notRight.reason.too_early",
  not_a_request: "home.notRight.reason.not_a_request",
};

type Mark = Readonly<{
  dealId: string;
  fingerprint: string;
  reason: (typeof NOT_RIGHT_REASONS)[number];
}>;

/** The reason said as a word, or the reason itself for one a later server adds. */
export function reasonWord(reason: string, t: Translator): string {
  const key = REASON_WORD[reason as keyof typeof REASON_WORD];
  return key ? t(key) : reason;
}

/** The line on a row whose advice the reader marked not right. */
export function notRightNote(
  row: Pick<HomeDealRow, "not_right">,
  t: Translator,
): string | undefined {
  const mark = row.not_right;
  return mark
    ? t("home.notRight.held", { reason: reasonWord(mark.reason, t) })
    : undefined;
}

/** The answer to a reason given for advice the deal no longer gives. */
class AdviceChanged extends Error {}

/**
 * Says Margince's advice on a deal was not right and why. The mark is stored
 * with the advice it refused, so the advice returns only when new evidence
 * changes it. The Undo in the toast takes the mark back.
 */
function useNotRight() {
  const t = useT();
  const client = useQueryClient();
  return useSetAside<Mark>({
    setAside: async ({ dealId, fingerprint, reason }) => {
      const result = await api.POST("/deals/{id}/move/dismiss", {
        params: { path: { id: dealId } },
        body: { fingerprint, reason },
      });
      if (result.response?.status === 409) {
        // The screen was stale. Read the current advice, then say so.
        await Promise.all([
          client.invalidateQueries({ queryKey: homeDealsKey }),
          client.invalidateQueries({ queryKey: ["deal-status", dealId] }),
        ]);
        throw new AdviceChanged();
      }
      unwrap(result, t);
    },
    restore: async ({ dealId, fingerprint }) => {
      unwrap(
        await api.DELETE("/deals/{id}/move/dismiss", {
          params: { path: { id: dealId }, query: { fingerprint } },
        }),
        t,
      );
    },
    refresh: () => client.invalidateQueries({ queryKey: homeDealsKey }),
    idOf: (mark) => mark.dealId,
    removed: t("home.notRight.done"),
    restored: t("home.notRight.restored"),
  });
}

/** The "Not right" link of the deal drawer, with its four reasons. */
export function NotRight({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const away = useNotRight();
  const fingerprint = row.recommendation_id;
  if (!fingerprint || row.not_right) return null;
  const mark = (reason: Mark["reason"]): Mark => ({
    dealId: row.id,
    fingerprint,
    reason,
  });
  // One press per deal, whichever reason it gave.
  const { pending, failure } = away.deferOf(mark(NOT_RIGHT_REASONS[0]));
  return (
    <span className="home-notright">
      <OverflowMenu
        label={t("home.notRight.label")}
        text={t("home.notRight.open")}
        face="button"
        icon={<ChevronDown aria-hidden="true" />}
        glyphs="none"
        pending={pending}
      >
        {NOT_RIGHT_REASONS.map((reason) => (
          <Button
            key={reason}
            onClick={() => away.deferOf(mark(reason)).onDefer()}
          >
            {reasonWord(reason, t)}
          </Button>
        ))}
        <p className="t-caption">{t("home.focus.notRightHelp")}</p>
      </OverflowMenu>
      {failure && (
        <WriteRefused
          titleKey="home.notRight.failed"
          message={
            failure instanceof AdviceChanged
              ? t("home.notRight.changed")
              : undefined
          }
          error={failure}
        />
      )}
    </span>
  );
}
