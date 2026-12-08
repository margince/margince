// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import {
  TeamPicker,
  VISIBILITY_LABEL,
  VisibilityChoice,
} from "../../components/readerteam";
import { Callout } from "../../design-system/callout";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import {
  blankRequired,
  problemCodeOf,
  problemDetailsOf,
  problemFieldErrorsOf,
  problemMessageOf,
  problemStatus,
  unwrap,
} from "../../lib/problem";

type BusinessConnection = components["schemas"]["TelegramBusinessConnection"];
type Team = components["schemas"]["Team"];
type Visibility = "held" | "shared";

const HINTS: Record<Visibility, MessageKey> = {
  held: "connectors.tgbiz.visibilityHeldHint",
  shared: "connectors.tgbiz.visibilitySharedHint",
};

// The team that already reads a chat account whose connect or approval named
// another team. The account keeps its seat, and the seat keeps its readers.
export function seatTeamOf(error: unknown): string | null {
  if (problemCodeOf(error) !== "chat_account_readers_differ") {
    return null;
  }
  const team = problemDetailsOf(error)?.reader_team_id;
  return typeof team === "string" && team !== "" ? team : null;
}

export function readersDifferMessage(
  error: unknown,
  teams: readonly Team[],
  t: ReturnType<typeof useT>,
): string | null {
  const seated = seatTeamOf(error);
  if (!seated) {
    return null;
  }
  const team =
    teams.find((candidate) => candidate.id === seated)?.name ??
    t("connectors.tgbiz.unknownTeam");
  return t("connectors.business.readersDiffer", { team });
}

// Any other 409 is the owner switching the link off while the dialog was open.
function approveError(
  error: unknown,
  teams: readonly Team[],
  t: ReturnType<typeof useT>,
): string | null {
  if (!error) {
    return null;
  }
  const readers = readersDifferMessage(error, teams, t);
  if (readers) {
    return readers;
  }
  if (
    problemFieldErrorsOf(error).some(
      (fault) => fault.code === "reader_team_required",
    )
  ) {
    return t("connectors.tgbiz.readerTeamRequired");
  }
  if (problemStatus(error) === 409) {
    return t("connectors.tgbiz.approveConflict");
  }
  return problemMessageOf(error, t);
}

/** Approves a link as a company account read by the team the admin picks. */
export function ApproveBusinessDialog({
  connection,
  teams,
  onClose,
  onDone,
  onSwitchedOff,
  returnFocusTo,
}: Readonly<{
  connection: BusinessConnection;
  teams: readonly Team[];
  onClose: () => void;
  onDone: (approved: BusinessConnection) => void;
  onSwitchedOff: () => void;
  returnFocusTo?: () => HTMLElement | null;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const [team, setTeam] = useState(connection.readerTeamId ?? "");
  // The server's answer to a refused pick replaces the seat the row knew.
  const [earlier, setEarlier] = useState(connection.readerTeamId);
  const approve = useMutation({
    mutationFn: async (readerTeamId: string) =>
      unwrap(
        await api.POST("/channel-connections/telegram-business/{id}/approve", {
          params: { path: { id: connection.id } },
          body: { readerTeamId },
        }),
      ),
    onSuccess: onDone,
    onError: (error) => {
      const seated = seatTeamOf(error);
      if (seated) {
        setTeam(seated);
        setEarlier(seated);
      } else if (problemStatus(error) === 409) {
        onSwitchedOff();
      }
    },
  });
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("connectors.tgbiz.approveTitle", {
        owner: connection.ownerLabel,
      })}
      confirmLabel={t("connectors.tgbiz.approve")}
      bodyRef={faultsRoot}
      returnFocusTo={returnFocusTo}
      pending={approve.isPending}
      error={approveError(approve.error, teams, t)}
      onConfirm={() => {
        const blank = blankRequired(locale, {
          readerTeamId: [t("sharedMailboxes.readerTeam"), team],
        });
        if (!faults.show(blank)) {
          approve.mutate(team);
        }
      }}
    >
      <div className="form-stack">
        <p>{t("connectors.tgbiz.approveBody")}</p>
        {connection.captureEnabled === false && (
          <p>{t("connectors.business.captureOffReason")}</p>
        )}
        <TeamPicker
          teams={teams}
          value={team}
          onChange={(id) => {
            setTeam(id);
            faults.edited("readerTeamId");
          }}
          error={faults.of("readerTeamId")}
          hint={teamHint(earlier, team, teams, t)}
        />
      </div>
    </ConfirmModal>
  );
}

// A first approval makes a seat, which starts held. An account linked again keeps
// its earlier seat as it was: another team is refused until Change who reads moves it.
function teamHint(
  earlier: string | null | undefined,
  picked: string,
  teams: readonly Team[],
  t: ReturnType<typeof useT>,
): string | undefined {
  const nameOf = (id: string) =>
    teams.find((candidate) => candidate.id === id)?.name ??
    t("connectors.tgbiz.unknownTeam");
  if (!earlier) {
    return picked
      ? t("connectors.tgbiz.approveHeld", {
          held: t(VISIBILITY_LABEL.held),
          team: nameOf(picked),
          change: t("connectors.tgbiz.changeReaders"),
        })
      : undefined;
  }
  return t(
    picked === earlier
      ? "connectors.tgbiz.earlierTeam"
      : "connectors.tgbiz.earlierTeamKept",
    { team: nameOf(earlier) },
  );
}

/** Changes who reads an approved company account's messages. */
export function BusinessVisibilityDialog({
  owner,
  mailVisibility,
  teams,
  readerTeamId,
  patch,
  onClose,
  onDone,
}: Readonly<{
  owner: string;
  mailVisibility?: BusinessConnection["mailVisibility"];
  teams?: readonly Team[];
  readerTeamId?: string | null;
  patch: (next: Visibility, readerTeamId?: string) => Promise<unknown>;
  onClose: () => void;
  onDone: () => void;
}>) {
  const t = useT();
  const current: Visibility = mailVisibility === "shared" ? "shared" : "held";
  const [visibility, setVisibility] = useState<Visibility>(current);
  const [team, setTeam] = useState(readerTeamId ?? "");
  const change = useMutation({
    mutationFn: (next: { visibility: Visibility; team: string }) =>
      patch(next.visibility, next.team || undefined),
    onSuccess: onDone,
  });
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("connectors.tgbiz.visibilityTitle", {
        owner,
      })}
      confirmLabel={t("connectors.tgbiz.visibilityConfirm")}
      confirmDisabled={visibility === current && team === (readerTeamId ?? "")}
      pending={change.isPending}
      error={change.isError ? problemMessageOf(change.error, t) : null}
      onConfirm={() =>
        change.mutate({ visibility, team: team === readerTeamId ? "" : team })
      }
    >
      <div className="form-stack">
        {teams && <TeamPicker teams={teams} value={team} onChange={setTeam} />}
        <VisibilityChoice
          value={visibility}
          onChange={setVisibility}
          hints={HINTS}
        />
        <Callout
          tone="warning"
          title={t("connectors.tgbiz.visibilityWarning")}
        />
      </div>
    </ConfirmModal>
  );
}
