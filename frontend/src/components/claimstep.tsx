// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../design-system/atoms";
import type { FocusStep } from "../design-system/focuscard";
import { WriteRefused } from "../design-system/querystates";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { useMemberName } from "../lib/membernames";

type ClaimedKind = "lead" | "contact";

type ClaimWrite = Readonly<{
  isPending: boolean;
  isError: boolean;
  error: unknown;
  mutate: (version: number | undefined) => void;
}>;

const WORDS = {
  lead: {
    title: "lead.claim.title",
    action: "lead.claim.action",
    taken: "lead.claim.taken",
    refused: "lead.claim.refused",
  },
  contact: {
    title: "contact.claim.title",
    action: "contact.claim.action",
    taken: "contact.claim.taken",
    refused: "contact.claim.refused",
  },
} as const satisfies Record<ClaimedKind, Record<string, MessageKey>>;

/**
 * The one step a record nobody owns has, for everyone who may take it: keep it,
 * or pick the colleague it goes to.
 */
export function claimStep(
  kind: ClaimedKind,
  version: number | undefined,
  claim: ClaimWrite,
  onAssign: () => void,
  t: ReturnType<typeof useT>,
): FocusStep {
  return {
    key: `${kind}-claim`,
    kind: "urgent",
    title: t(WORDS[kind].title),
    sub: t("record.claim.sub"),
    action: (
      <>
        <Button
          variant="primary"
          pending={claim.isPending}
          onClick={() => claim.mutate(version)}
        >
          {t(WORDS[kind].action)}
        </Button>
        <Button disabled={claim.isPending} onClick={onAssign}>
          {t("record.assign.action")}
        </Button>
      </>
    ),
  };
}

/**
 * Why a claim did not land. The page has read the record again by now, so an
 * owner on it is the colleague who was first.
 */
export function ClaimRefused({
  kind,
  ownerId,
  claim,
}: Readonly<{
  kind: ClaimedKind;
  ownerId: string | null | undefined;
  claim: ClaimWrite;
}>) {
  const t = useT();
  const winner = useMemberName(ownerId).data;
  if (!claim.isError) {
    return null;
  }
  return (
    <WriteRefused
      titleKey={ownerId ? WORDS[kind].taken : WORDS[kind].refused}
      message={winner ? t("record.claim.takenBy", { name: winner }) : undefined}
      error={claim.error}
    />
  );
}
