import {
  type QueryClient,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useRef, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { useUnsavedGuard } from "../../components/unsaved";
import { Button, TextInput } from "../../design-system/atoms";
import { liveDialogs } from "../../design-system/dialogfocus";
import { ErrorLine } from "../../design-system/errorline";
import { FieldEditDialog } from "../../design-system/fieldeditdialog";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { SourceQuote } from "../../design-system/sourcequote";
import { profileFieldLabel } from "../../format/companyprofilelabels";
import { formatDateTimeAbbrev } from "../../format/format";
import { type Translator, useLocale, useT } from "../../i18n";
import { useHoldsAdminRole } from "../../lib/capability";
import { factFieldLabelKey } from "../../lib/factview";
import { blankRequired, unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import {
  claimEvidenceKey,
  companyFactsQuery,
  factsKey,
  settleFacts,
} from "./companyfacts.query";
import { useSettledWrite } from "./companyopenedits";
import "./evidenceverdict.css";

// A human's verdict on a machine's claim. Confirm moves no value; Correct
// replaces it and keeps the quote and source. Later reads leave both alone.

type ProfileField = components["schemas"]["CompanyProfileField"];
type CompanyFact = components["schemas"]["CompanyFact"];

// A claim a human can rule on, in the one shape both sidecars reduce to. The
// two differ in how they are addressed — a profile field by its key, a fact by
// `<field>:<value_key>` — and in nothing else that matters here.
export type EvidenceClaim = {
  // The claimed field's name, which decides who may correct it.
  field: string;
  labelOf: (t: Translator) => string;
  // The words the value was read from.
  quote?: string | null;
  value: string;
  source: string;
  verifiedAt?: string | null;
  verifiedBy?: string | null;
  // Where the write goes. Built by the caller because only it knows which
  // sidecar this claim came from.
  confirmPath: () => Promise<void>;
  correctPath: (value: string) => Promise<void>;
  // The claim as the server holds it now, or undefined once it is gone.
  reread: (queryClient: QueryClient) => Promise<EvidenceClaim | undefined>;
};

// The one read of a company's profile fields, and the one key everything that
// writes them invalidates.
//
// Two surfaces show these claims — the Overview's own card and the record
// rail's identity rows — and both write through the same endpoint. Spelled
// twice, the two would drift the first time either added a `staleTime` or a
// `select`, and the two surfaces would then disagree about a record they are
// showing side by side.
export function useCompanyProfileFields(companyId: string) {
  return useQuery(profileFieldsQuery(companyId));
}

function profileFieldsQuery(companyId: string) {
  return queryOptions({
    queryKey: profileFieldsKey(companyId),
    queryFn: async () => {
      const data = unwrap(
        await api.GET("/companies/{id}/profile-fields", {
          params: { path: { id: companyId } },
        }),
      );
      return data.data ?? [];
    },
  });
}

// React Query matches key segments exactly, so a near-miss spelling invalidates
// nothing and a surface goes on showing a claim the human already settled.
export function profileFieldsKey(companyId: string) {
  return ["company-profile-fields", companyId] as const;
}

export function profileFieldClaim(
  companyId: string,
  field: ProfileField,
): EvidenceClaim {
  return {
    field: field.field,
    labelOf: (t) => profileFieldLabel(field.field, t),
    quote: field.evidence_snippet,
    value: field.value,
    source: field.source,
    verifiedAt: field.verified_at,
    verifiedBy: field.verified_by,
    confirmPath: async () => {
      unwrap(
        await api.POST("/companies/{id}/profile-fields/{field}/confirm", {
          params: {
            path: { id: companyId, field: field.field },
            ...ifMatch(requireVersion(field.version)),
          },
        }),
      );
    },
    correctPath: async (value) => {
      unwrap(
        await api.PATCH("/companies/{id}/profile-fields/{field}", {
          params: {
            path: { id: companyId, field: field.field },
            // Both verbs pin the row they answer for. A confirmation is a human
            // agreeing with a value they READ, so it is the verb a stale version
            // damages most: agreeing with a claim that has since been corrected
            // stamps a contact's name on a value they never saw.
            ...ifMatch(requireVersion(field.version)),
          },
          body: { value },
        }),
      );
    },
    reread: async (queryClient) => {
      const rows = await queryClient.fetchQuery({
        ...profileFieldsQuery(companyId),
        staleTime: 0,
      });
      const now = rows.find((row) => row.field === field.field);
      return now && profileFieldClaim(companyId, now);
    },
  };
}

export function factClaim(companyId: string, fact: CompanyFact): EvidenceClaim {
  // The contract addresses a fact as `<field>:<value_key>`. A single-value fact
  // carries an empty value_key and so ends in a bare colon — which is the
  // spelling, not a missing half.
  const factKey = `${fact.field}:${fact.value_key}`;
  return {
    field: fact.field,
    labelOf: (t) => t(factFieldLabelKey(fact.field)),
    quote: fact.evidence_snippet,
    value: fact.value,
    source: fact.source,
    verifiedAt: fact.verified_at,
    verifiedBy: fact.verified_by,
    confirmPath: async () => {
      unwrap(
        await api.POST("/companies/{id}/facts/{factKey}/confirm", {
          params: {
            path: { id: companyId, factKey },
            ...ifMatch(requireVersion(fact.version)),
          },
        }),
      );
    },
    correctPath: async (value) => {
      unwrap(
        await api.PATCH("/companies/{id}/facts/{factKey}", {
          params: {
            path: { id: companyId, factKey },
            ...ifMatch(requireVersion(fact.version)),
          },
          body: { value },
        }),
      );
    },
    reread: async (queryClient) => {
      const rows = await queryClient.fetchQuery({
        ...companyFactsQuery(companyId),
        staleTime: 0,
      });
      const now = rows.find((row) => row.id === fact.id);
      return now && factClaim(companyId, now);
    },
  };
}

type ClaimHolder = Readonly<{ id: string; is_anchor: boolean }>;

// A verdict changes the sidecar and, for a canonical field, the company row, so
// every read that shows either goes stale together.
export async function settleClaims(
  queryClient: QueryClient,
  company: ClaimHolder,
) {
  await Promise.all([
    settleFacts(queryClient, company),
    queryClient.invalidateQueries({ queryKey: profileFieldsKey(company.id) }),
  ]);
}

// Not a refetch: its answer may take away the row that says why it was refused.
function outdateClaims(queryClient: QueryClient, { id }: ClaimHolder) {
  for (const queryKey of [
    factsKey(id),
    profileFieldsKey(id),
    claimEvidenceKey(id),
  ]) {
    void queryClient.invalidateQueries({ queryKey, refetchType: "none" });
  }
}

// With its receipt, which offers no verdict beside a row of another version.
function rereadClaim(
  queryClient: QueryClient,
  { id }: ClaimHolder,
  claim: EvidenceClaim,
) {
  void queryClient.invalidateQueries({ queryKey: claimEvidenceKey(id) });
  return claim.reread(queryClient);
}

/**
 * The correction of one claim. `ruled` is the claim as it stood at the press,
 * so a refetch cannot move the version the save is pinned to.
 */
export function CorrectClaimDialog({
  open,
  company,
  ruled,
  onClose,
  onCorrected,
}: Readonly<{
  open: boolean;
  company: ClaimHolder;
  ruled: EvidenceClaim;
  onClose: () => void;
  onCorrected?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const correct = useMutation({
    mutationFn: (sent: Readonly<{ ruled: EvidenceClaim; value: string }>) =>
      sent.ruled.correctPath(sent.value),
  });
  const store = useSettledWrite(open);
  const [dirty, setDirty] = useState(false);
  useUnsavedGuard(dirty);
  const valueLabel = t("evidence.correctedValue");
  return (
    <FieldEditDialog
      open={open}
      label={t("co.facts.correctTitle", { kind: ruled.labelOf(t) })}
      value={ruled.value}
      hint={t("co.facts.keepNote")}
      settle={(draft) => draft.trim()}
      check={(next) =>
        blankRequired(locale, { value: [valueLabel, next] }).get("value")
      }
      onClose={onClose}
      onSave={async (value) => {
        await store(
          () => correct.mutateAsync({ ruled, value }),
          () => settleClaims(queryClient, company),
        );
        onCorrected?.();
      }}
      onDirtyChange={setDirty}
    >
      {({ control, draft, setDraft, saving }) => (
        <>
          <SourceQuote
            quiet
            snippet={ruled.quote}
            value={ruled.value}
            className="evidence-verdict-quote"
          />
          <TextInput
            {...control}
            aria-label={valueLabel}
            value={draft}
            readOnly={saving}
            onChange={(event) => setDraft(event.target.value)}
          />
        </>
      )}
    </FieldEditDialog>
  );
}

/**
 * One claim's correction, for a component to draw outside whatever a refetch
 * may take away. `EvidenceVerdict` hands `correct` the claim as it was pressed.
 */
export function useClaimCorrection(company: ClaimHolder, canEdit: boolean) {
  const [ruled, setRuled] = useState<EvidenceClaim>();
  const [correcting, setCorrecting] = useState(false);
  const open = correcting && canEdit;
  return {
    open,
    correct: (claim: EvidenceClaim) => {
      setRuled(claim);
      setCorrecting(true);
    },
    element: ruled && (
      <CorrectClaimDialog
        open={open}
        company={company}
        ruled={ruled}
        onClose={() => setCorrecting(false)}
      />
    ),
  };
}

export function EvidenceVerdict({
  companyId,
  anchor,
  claim,
  canEdit,
  outdated = false,
  onCorrect,
}: Readonly<{
  companyId: string;
  // The record's `is_anchor`: its claims are also the settings company profile.
  anchor: boolean;
  claim: EvidenceClaim;
  canEdit: boolean;
  // The caller found the value too old to count, so an agent's needs a verdict.
  outdated?: boolean;
  // Opens the correction, which the caller draws; see `useClaimCorrection`.
  onCorrect: (claim: EvidenceClaim) => void;
}>) {
  const box = useRef<HTMLSpanElement>(null);
  const line = useStandingLine(claim);
  const standing = outdated && claim.source === "agent" ? undefined : line;
  if (standing === undefined && !canEdit) {
    return null;
  }
  return (
    <span className="evidence-verdict arrival-focus" ref={box} tabIndex={-1}>
      {standing === undefined ? (
        <ClaimVerbs
          company={{ id: companyId, is_anchor: anchor }}
          claim={claim}
          onCorrect={onCorrect}
          // The receipt may leave with the verbs it held.
          landing={() => box.current ?? liveDialogs().at(-1) ?? null}
        />
      ) : (
        <span className="t-caption">{standing}</span>
      )}
    </span>
  );
}

/** Whether somebody stands behind a claim, so that no Confirm is offered. */
export function isStandingClaim(claim: Readonly<{ source: string }>): boolean {
  return claim.source === "human" || claim.source === "agent";
}

/** Who already stands behind a claim, or undefined while a verdict is open. */
function useStandingLine(claim: EvidenceClaim): string | undefined {
  const t = useT();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  if (!isStandingClaim(claim)) {
    return undefined;
  }
  // Said as an agent's: the automatic refresh leaves the value alone, and no
  // time shows because nothing was verified.
  if (claim.source === "agent") {
    return t("evidence.agentSet");
  }
  return claim.verifiedAt
    ? t("evidence.confirmedAt", {
        when: formatDateTimeAbbrev(claim.verifiedAt, locale, readerZone),
      })
    : t("evidence.humanSet");
}

type Confirmation = Readonly<{
  company: ClaimHolder;
  ruled: EvidenceClaim;
  // The last press was refused, so this one reads the claim again first.
  refused: boolean;
}>;

function ClaimVerbs({
  company,
  claim,
  onCorrect,
  landing,
}: Readonly<{
  company: ClaimHolder;
  claim: EvidenceClaim;
  onCorrect: (claim: EvidenceClaim) => void;
  landing: () => HTMLElement | null;
}>) {
  const t = useT();
  const queryClient = useQueryClient();
  const admin = useHoldsAdminRole();
  // The installation's own name is an administrator's to change, so a rep who
  // may confirm it is not offered a correction the server would refuse.
  const mayCorrect =
    company.is_anchor && claim.field === "display_name" ? admin : true;
  const verbs = useRef<HTMLSpanElement>(null);
  useFocusHandoff(verbs, landing, { afterCommit: true });
  const confirm = useMutation({
    mutationFn: async ({ company, ruled, refused }: Confirmation) => {
      const now = refused
        ? await rereadClaim(queryClient, company, ruled)
        : ruled;
      // Nobody stands behind a value they have not read, or one already ruled on.
      if (now?.source !== "human" && now?.value === ruled.value) {
        await now.confirmPath();
      }
    },
    onSuccess: (_, sent) => settleClaims(queryClient, sent.company),
    onError: (_, sent) => outdateClaims(queryClient, sent.company),
  });
  // After a refused confirm the claim on screen is known to be old.
  const correctCurrent = useMutation({
    mutationFn: ({ company, ruled }: Omit<Confirmation, "refused">) =>
      rereadClaim(queryClient, company, ruled),
    onSuccess: (now) => now && onCorrect(now),
  });
  return (
    <>
      <span className="evidence-verdict-verbs" ref={verbs}>
        <Button
          pending={confirm.isPending}
          busyLabel={t("evidence.saving")}
          onClick={() =>
            confirm.mutate({ company, ruled: claim, refused: confirm.isError })
          }
        >
          {t("evidence.confirm")}
        </Button>
        {mayCorrect && (
          <Button
            pending={correctCurrent.isPending}
            onClick={() =>
              confirm.isError
                ? correctCurrent.mutate({ company, ruled: claim })
                : onCorrect(claim)
            }
          >
            {t("evidence.correct")}
          </Button>
        )}
      </span>
      <ErrorLine inline error={correctCurrent.error ?? confirm.error} />
    </>
  );
}
