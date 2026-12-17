import { hashKey, useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { requireVersion } from "../../api/version";
import { useRecordOwnerOptions } from "../../components/assigneepicker";
import { BULK_CONFIRM_ABOVE } from "../../components/bulkchangeapi";
import { RosterFailedLine } from "../../components/entityref";
import { Button } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { Select } from "../../design-system/select";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useLeadDisqualifyReasons } from "../../lib/leaddisqualifyreasons";
import { leadWriteKeys } from "../../lib/leadkeys";
import { leadIdentityName } from "../../lib/leadname";
import {
  ProblemError,
  problemMessageOf,
  throwProblem,
  unwrap,
} from "../../lib/problem";
import { useViewerId } from "../../lib/session";

type Lead = components["schemas"]["Lead"];

/** One row's outcome in a fan-out: it went through, or it did not and why. */
export type BulkOutcome = { id: string; name: string; error?: string };

/**
 * Which verb a bulk run applied, for the caller that has to say what moved.
 *
 * Each arm carries everything that verb's write needs, because this is also
 * the mutation's variable: a `mutationFn` reading an owner or a reason out of
 * render state would run whatever the previous render closed over, and the
 * click that carries the variable belongs to the render the reader pressed.
 */
export type AssignAction = {
  kind: "assign";
  /** Null hands the leads back to the unassigned queue. */
  ownerId: string | null;
  ownerName: string;
};
export type DisqualifyAction = { kind: "disqualify"; reasonId: string };
export type BulkAction = AssignAction | DisqualifyAction;

// What the server said about one lead, as a sentence for the reader — or
// undefined when the lead moved, which is the only outcome that is not a
// refusal to report.
//
// Assigning a lead to the owner it already has is still `assigned`: the writer
// records the assignment as an act rather than skipping it, so a re-run says
// what it did instead of claiming it did nothing.
function assignOutcomeMessage(
  outcome: components["schemas"]["AssignLeadOutcomeKind"],
  t: ReturnType<typeof useT>,
): string | undefined {
  switch (outcome) {
    case "assigned":
      return undefined;
    case "conflict":
      return t("lead.bulkOutcomeConflict");
    case "forbidden":
      return t("lead.bulkOutcomeForbidden");
    default:
      return t("lead.bulkOutcomeNotFound");
  }
}

/** The sentence a run that moved rows ends with, naming how many and what. */
export function useBulkDoneMessage() {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (moved: number, action: BulkAction, skipped = 0) => {
    const count = formatNumber(moved, locale);
    if (action.kind === "disqualify") {
      const done = plural("lead.bulkDisqualifiedDone", moved, { count });
      if (!skipped) return done;
      const missed = t("lead.archiveSkipped", {
        count: formatNumber(skipped, locale),
      });
      return moved ? [done, missed].join(" ") : missed;
    }
    return action.ownerId === null
      ? plural("lead.bulkUnassignedDone", moved, { count })
      : plural("lead.bulkAssignedDone", moved, {
          count,
          owner: action.ownerName,
        });
  };
}

/**
 * One bulk run: the verb, and the rows it applies to.
 *
 * The rows travel WITH the verb rather than being read off the `leads` prop
 * inside the mutation. The press belongs to the render that drew the bar, so
 * the selection it hands over is the one the reader could see — a `mutationFn`
 * reaching for the prop runs against whichever render it closed over, and a
 * selection that changed underneath would send writes for rows nobody chose.
 */
type BulkRun = { action: BulkAction; rows: readonly Lead[] };

// The owner list's value for "nobody": no seat id can be this word.
const UNASSIGNED = "unassigned";

export function LeadBulkBar({
  leads,
  canDisqualify,
  onDone,
}: Readonly<{
  /** The selected rows, with the versions the list currently holds. */
  leads: readonly Lead[];
  canDisqualify: boolean;
  /** Called after any run — the caller refetches and clears the selection. */
  onDone: (outcomes: readonly BulkOutcome[], action: BulkAction) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  const queryClient = useQueryClient();
  const [ownerId, setOwnerId] = useState("");
  const owners = useRecordOwnerOptions();
  const viewerId = useViewerId();
  // The queue first, then the viewer, then everyone by name.
  const ownerChoices = [
    { value: UNASSIGNED, label: t("lead.unassigned") },
    ...owners.options.filter((owner) => owner.value === viewerId),
    ...owners.options.filter((owner) => owner.value !== viewerId),
  ];
  const [confirmingAssign, setConfirmingAssign] = useState(false);
  const [outcomes, setOutcomes] = useState<readonly BulkOutcome[]>([]);

  const apply = async (lead: Lead, action: DisqualifyAction) => {
    unwrap(
      await api.DELETE("/leads/{id}", {
        params: { path: { id: lead.id } },
        body: {
          reason_id: action.reasonId,
          dormant_version:
            lead.assessment_status === "dormant"
              ? requireVersion(lead.version)
              : undefined,
        },
      }),
      t,
    );
  };

  // Assignment is ONE request for the whole selection, because the server owns
  // the rule about who may receive a lead and asking it forty times over forty
  // round trips answered forty times as slowly for no more safety. The server
  // checks the destination once before writing anything and then answers for
  // each lead, so the outcomes below are its words rather than this screen's
  // reading of forty separate refusals.
  const assignAll = async (
    rows: readonly Lead[],
    action: AssignAction,
  ): Promise<BulkOutcome[]> => {
    const { data, error } = await api.POST("/leads/assign-bulk", {
      body: {
        owner_id: action.ownerId,
        leads: rows.map((lead) => ({ id: lead.id, version: lead.version })),
      },
    });
    if (error) {
      throwProblem(error, t);
    }
    const byId = new Map(rows.map((lead) => [lead.id, lead]));
    return (data?.results ?? []).map((result) => {
      const lead = byId.get(result.lead_id);
      const name = (lead && leadIdentityName(lead)) || result.lead_id;
      return {
        id: result.lead_id,
        name,
        error: assignOutcomeMessage(result.outcome, t),
      };
    });
  };

  const run = useMutation({
    mutationFn: async ({ action, rows }: BulkRun): Promise<BulkOutcome[]> => {
      if (action.kind === "assign") {
        return assignAll(rows, action);
      }
      // Disqualify stays a row at a time: it is a DELETE per lead with its own
      // reason, and it has no bulk twin on the server to send it to.
      // Sequential, not Promise.all: a bulk verb over a work queue is a
      // handful of rows, and a burst of concurrent writes against one
      // rep's own leads buys nothing but contention.
      return rows.reduce<Promise<BulkOutcome[]>>(async (acc, lead) => {
        const done = await acc;
        // The id, not the word: this name goes into a per-row outcome the
        // reader reads back afterwards, and two unnamed leads must be tellable
        // apart there.
        const name = leadIdentityName(lead) || lead.id;
        try {
          await apply(lead, action);
          done.push({ id: lead.id, name });
        } catch (error) {
          done.push({
            id: lead.id,
            name,
            error:
              error instanceof ProblemError
                ? problemMessageOf(error, t)
                : t("lead.bulkFailedRow"),
          });
        }
        return done;
      }, Promise.resolve([]));
    },
    onSuccess: async (result, { action }) => {
      // Even refused rows need fresh versions before the reader can retry.
      const keys = result.flatMap((row) => leadWriteKeys(row.id));
      const unique = new Map(keys.map((key) => [hashKey(key), key]));
      await Promise.all(
        Array.from(unique.values(), (queryKey) =>
          queryClient.invalidateQueries({ queryKey }),
        ),
      );
      setOutcomes(result);
      onDone(result, action);
    },
  });

  const ownerName =
    ownerChoices.find((option) => option.value === ownerId)?.label ?? ownerId;
  const unassigning = ownerId === UNASSIGNED;
  const assign = () => {
    setConfirmingAssign(false);
    run.mutate({
      action: {
        kind: "assign",
        ownerId: unassigning ? null : ownerId,
        ownerName,
      },
      rows: leads,
    });
  };
  const largeChange = leads.length > BULK_CONFIRM_ABOVE && (
    <Callout tone="warning" title={t("bulk.largeTitle")}>
      {t("bulk.largeBody")}
    </Callout>
  );
  const failed = outcomes.filter((o) => o.error);
  return (
    <>
      <span className="t-caption">
        {t("lead.bulkSelected", { count: formatNumber(leads.length, locale) })}
      </span>
      <Select
        aria-label={t("lead.bulkOwner")}
        value={ownerId}
        placeholder={t("lead.bulkOwnerPick")}
        disabled={run.isPending}
        onChange={setOwnerId}
        options={ownerChoices}
      />
      <Button
        variant="primary"
        disabled={run.isPending || ownerId === "" || leads.length === 0}
        onClick={() => setConfirmingAssign(true)}
      >
        {t("lead.bulkAssign")}
      </Button>
      <RosterFailedLine kind="user" roster={owners.roster} />
      {canDisqualify && (
        <CloseLeads
          leads={leads}
          pending={run.isPending}
          closing={run.variables?.action.kind === "disqualify"}
          largeChange={largeChange}
          onRun={run.mutate}
        />
      )}
      <ConfirmModal
        open={confirmingAssign}
        onClose={() => setConfirmingAssign(false)}
        title={
          unassigning
            ? plural("lead.bulkUnassignTitle", leads.length, {
                count: formatNumber(leads.length, locale),
              })
            : plural("lead.bulkAssignTitle", leads.length, {
                count: formatNumber(leads.length, locale),
                owner: ownerName,
              })
        }
        confirmLabel={t(unassigning ? "lead.bulkReturn" : "lead.bulkAssign")}
        onConfirm={assign}
        pending={run.isPending}
      >
        {largeChange}
      </ConfirmModal>
      {/* A run refused as a WHOLE says so on its own. The per-row list below
          reads `outcomes`, which only fills on success — so a destination the
          server refused before touching any lead left the reader pressing
          Assign and watching nothing happen. */}
      <ErrorLine inline error={run.error} />
      {failed.length > 0 && (
        <ErrorLine inline>
          {t("lead.bulkFailed", {
            count: formatNumber(failed.length, locale),
          })}{" "}
          {failed.map((o) => `${o.name}: ${o.error}`).join(" · ")}
        </ErrorLine>
      )}
    </>
  );
}

function CloseLeads({
  leads,
  pending,
  closing,
  largeChange,
  onRun,
}: Readonly<{
  leads: readonly Lead[];
  pending: boolean;
  closing: boolean;
  largeChange: ReactNode;
  onRun: (run: BulkRun) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [reasonId, setReasonId] = useState("");
  const [review, setReview] = useState<readonly Lead[] | null>(null);
  const reviewed = review ?? leads;
  const { allDormant, hasDormant, changed } = archiveReview(reviewed, leads);
  // The reason is asked for once Disqualify is pressed without one, not before.
  const [reasonAsked, setReasonAsked] = useState(false);
  const reasonHintId = useId();
  const reasons = useLeadDisqualifyReasons();
  const activeReasons = (
    Array.isArray(reasons.data) ? reasons.data : []
  ).filter((reason) => reason.active);
  const disqualify = () => {
    if (!review || changed || !reasonLabel) return;
    setReview(null);
    onRun({ action: { kind: "disqualify", reasonId }, rows: review });
  };
  const reasonLabel =
    activeReasons.find((reason) => reason.id === reasonId)?.label ?? "";

  const needsReason = reasonAsked && !reasonLabel;

  return (
    <>
      <Select
        aria-label={t("lead.disqualify.reason")}
        value={reasonId}
        placeholder={t("lead.disqualify.pickReason")}
        disabled={pending}
        onChange={setReasonId}
        options={activeReasons.map((reason) => ({
          value: reason.id,
          label: reason.label,
        }))}
      />
      <Button
        disabled={leads.length === 0 || (pending && !closing)}
        pending={pending && closing}
        aria-describedby={needsReason ? reasonHintId : undefined}
        onClick={() => (reasonLabel ? setReview(leads) : setReasonAsked(true))}
      >
        {t(allDormant ? "lead.reviewArchive" : "lead.bulkDisqualify")}
      </Button>
      {needsReason && (
        <ErrorLine inline id={reasonHintId}>
          {t("lead.disqualify.reasonRequired")}
        </ErrorLine>
      )}
      <ConfirmModal
        open={review !== null}
        onClose={() => setReview(null)}
        title={plural("lead.bulkDisqualifyTitle", reviewed.length, {
          count: formatNumber(reviewed.length, locale),
        })}
        confirmLabel={t(
          hasDormant ? "lead.confirmArchive" : "lead.bulkDisqualify",
        )}
        confirmVariant="danger"
        confirmDisabled={changed || !reasonLabel}
        confirmReason={
          changed || !reasonLabel ? t("lead.archiveChanged") : undefined
        }
        onConfirm={disqualify}
        pending={pending}
      >
        {largeChange}
        <p>{t("lead.bulkDisqualifyBody", { reason: reasonLabel })}</p>
        {hasDormant && (
          <>
            <p>{t("lead.archiveBody")}</p>
            <ul className="lead-plainlist">
              {reviewed.map((row) => (
                <li key={row.id}>
                  <strong>{leadIdentityName(row) || row.id}</strong>
                  {row.full_name &&
                    row.email &&
                    row.full_name !== row.email && <span> · {row.email}</span>}
                </li>
              ))}
            </ul>
          </>
        )}
      </ConfirmModal>
    </>
  );
}

function archiveReview(reviewed: readonly Lead[], leads: readonly Lead[]) {
  const allDormant =
    reviewed.length > 0 &&
    reviewed.every((row) => row.assessment_status === "dormant");
  const hasDormant = reviewed.some(
    (row) => row.assessment_status === "dormant",
  );
  const changed =
    reviewed.length !== leads.length ||
    reviewed.some(
      (row, i) =>
        row.id !== leads[i]?.id ||
        row.version !== leads[i]?.version ||
        row.assessment_status !== leads[i]?.assessment_status,
    );
  return { allDormant, hasDormant, changed };
}
