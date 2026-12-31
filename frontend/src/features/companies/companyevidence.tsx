import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { EntityRef } from "../../components/entityref";
import {
  Badge,
  Button,
  EmptyState,
  Modal,
  Skeleton,
} from "../../design-system/atoms";
import { liveDialogs } from "../../design-system/dialogfocus";
import { Heading } from "../../design-system/heading";
import { formatDateTimeAbbrev, formatNumber } from "../../format/format";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { isEntityKind } from "../../lib/entity";
import { historyFieldLabel } from "../../lib/historyfieldlabels";
import { labelFor } from "../../lib/labelfor";
import { unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { claimEvidenceKey, useCompanyFacts } from "./companyfacts.query";
import { useLandingAfter } from "./companyopenedits";
import {
  type EvidenceClaim,
  EvidenceVerdict,
  factClaim,
  profileFieldClaim,
  useClaimCorrection,
  useCompanyProfileFields,
} from "./evidenceverdict";

type Receipt = components["schemas"]["ClaimEvidence"];
type SourceKind = Receipt["source_kind"];

// Typed against the contract's own enum, so a provenance kind added upstream
// fails to compile rather than rendering as a blank label.
const KIND_LABELS: Record<SourceKind, MessageKey> = {
  site_read: "co.evidence.kind.site_read",
  connector: "co.evidence.kind.connector",
  human: "co.evidence.kind.human",
  migration: "co.evidence.kind.migration",
  rule: "co.evidence.kind.rule",
};

/**
 * The record a citation chip names.
 *
 * `entityType` is the contract's own union rather than a bare string, so the
 * page that routes a chip here narrows it once — at the routing decision, where
 * the knowledge lives — instead of asserting the type at the fetch.
 */
export type CitedRecord = {
  entityType: Receipt["entity_type"];
  entityId: string;
};

/**
 * EvidenceModal is the receipt behind one cited record: where the value came
 * from, when it was read, whether a contact has confirmed it — and what could
 * not be filled in.
 *
 * The gaps are shown, not hidden. A claim the reader was told is checkable,
 * with no source to check it against, is worth knowing about; rendering that
 * as a blank field would let it pass for a receipt that simply had nothing to
 * add.
 */
export function EvidenceModal({
  companyId,
  anchor,
  canEdit,
  cited,
  onClose,
  onStep,
}: Readonly<{
  companyId: string;
  // The record's `is_anchor` and its update grant, as the rest of the company
  // page reads them; they decide whether the verdict verbs are offered.
  anchor: boolean;
  canEdit: boolean;
  cited: CitedRecord;
  onClose: () => void;
  // Move to the neighbouring claim in the list that opened this. The ORDER is
  // the citing card's, not the drawer's: the drawer sees one receipt at a
  // time and has no idea what comes next. A card that offers no ordering gets
  // no arrows rather than arrows that guess.
  onStep?: (direction: -1 | 1) => void;
}>) {
  const t = useT();
  return (
    // A right-anchored DRAWER (mockup State C): the claim's own sentence stays
    // on screen behind it, which is the thing the reader is checking the
    // receipt against. A centred box covers it.
    <Modal
      open
      onClose={onClose}
      labelledBy="co-evidence-title"
      intent="drawer"
    >
      <Heading size="large" id="co-evidence-title" className="modal-title">
        {t("co.evidence.title")}
      </Heading>
      <CitedReceipt
        key={`${cited.entityType}:${cited.entityId}`}
        companyId={companyId}
        anchor={anchor}
        canEdit={canEdit}
        cited={cited}
      />
      <EvidenceSteps onStep={onStep} />
    </Modal>
  );
}

type CitedProps = Readonly<{
  companyId: string;
  anchor: boolean;
  canEdit: boolean;
  cited: CitedRecord;
}>;

function CitedReceipt({ companyId, anchor, canEdit, cited }: CitedProps) {
  const t = useT();
  const { locale } = useLocale();
  const receipt = useQuery({
    queryKey: [
      ...claimEvidenceKey(companyId),
      cited.entityType,
      cited.entityId,
    ],
    queryFn: async () => {
      return unwrap(
        await api.GET("/companies/{id}/evidence/{entityType}/{entityId}", {
          params: {
            path: {
              id: companyId,
              entityType: cited.entityType,
              entityId: cited.entityId,
            },
          },
        }),
      );
    },
  });

  const correction = useClaimCorrection(
    { id: companyId, is_anchor: anchor },
    canEdit,
  );
  useLandingAfter(correction.open, () => liveDialogs().at(-1) ?? null);

  const shown = receipt.data;
  return (
    <>
      {receipt.isPending ? (
        <Skeleton width="100%" height={120} />
      ) : !shown?.source_kind ? (
        <EmptyState>{t("co.evidence.unavailable")}</EmptyState>
      ) : (
        <div>
          {/* Which record the claim is about, as a way to it. A new tab keeps
              the claim this receipt is being checked against on screen. */}
          {isEntityKind(cited.entityType) && (
            <p>
              <strong>{t("co.evidence.record")}: </strong>
              <EntityRef kind={cited.entityType} id={cited.entityId} newTab />
            </p>
          )}
          <p>
            {shown.label ? `${shown.label}: ` : ""}
            {shown.value}
          </p>
          <p className="co-evidence-origin">
            <Badge>{t(labelFor(KIND_LABELS, shown.source_kind))}</Badge>{" "}
            <ExtractedMark receipt={shown} />{" "}
            {t("co.evidence.producedBy", { who: shown.produced_by })}
          </p>
          {shown.excerpt && (
            /* The verbatim span, quoted rather than paraphrased — the reader is
               comparing it against the source, so any rewording defeats it. */
            <blockquote className="co-evidence-excerpt">
              {shown.excerpt}
            </blockquote>
          )}
          <CitedVerdict
            claimVersion={shown.claim_version}
            companyId={companyId}
            anchor={anchor}
            canEdit={canEdit}
            cited={cited}
            onCorrect={correction.correct}
          />
          <EvidenceIdentity identity={shown.identity} />
          <EvidenceTimes
            retrievedAt={shown.retrieved_at}
            lastVerifiedAt={shown.last_verified_at}
            locale={locale}
          />
          {typeof shown.confidence === "number" && (
            <p className="co-evidence-line">
              {t("co.evidence.confidence", {
                percent: formatNumber(
                  Math.round(shown.confidence * 100),
                  locale,
                ),
              })}
            </p>
          )}
          {shown.gaps && shown.gaps.length > 0 && (
            <p className="co-evidence-gaps">
              {t("co.evidence.gaps", {
                fields: shown.gaps
                  .map((field) => evidenceFieldWord(field, t))
                  .join(", "),
              })}
            </p>
          )}
        </div>
      )}
      {/* Outside the states above: a new answer must not close it. */}
      {correction.element}
    </>
  );
}

// Confirm and Correct for the claim the receipt is about. The receipt names the
// claim by row id, but the verbs need its field key and version.
// So the row comes from the list reads the Overview cards use, and the verdict
// invalidates those same keys.
function CitedVerdict({
  claimVersion,
  companyId,
  anchor,
  canEdit,
  cited,
  onCorrect,
}: CitedProps &
  Readonly<{
    // The version the displayed receipt was built from. A list row of another
    // version is a different claim than the one on screen, so it gets no verbs.
    claimVersion?: number;
    onCorrect: (claim: EvidenceClaim) => void;
  }>) {
  const fields = useCompanyProfileFields(companyId).data;
  const facts = useCompanyFacts(companyId).data;
  let claim: EvidenceClaim | undefined;
  let version: number | undefined;
  if (cited.entityType === "profile_field") {
    const row = fields?.find((each) => each.id === cited.entityId);
    claim = row && profileFieldClaim(companyId, row);
    version = row?.version;
  } else if (cited.entityType === "fact") {
    const row = facts?.find((each) => each.id === cited.entityId);
    claim = row && factClaim(companyId, row);
    version = row?.version;
  }
  if (!claim || claimVersion === undefined || claimVersion !== version) {
    return null;
  }
  return (
    <p className="co-evidence-line">
      <EvidenceVerdict
        companyId={companyId}
        anchor={anchor}
        claim={claim}
        canEdit={canEdit}
        onCorrect={onCorrect}
      />
    </p>
  );
}

// "AI extracted · not yet confirmed", derived rather than stored: a MODEL read
// it out of something, and no contact has verified it since. The predicate is
// stated here rather than left implicit, because the badge makes a claim about
// a claim and a reader deserves to know what earned it.
//
// `site_read` alone. The other four are not model extractions and the badge
// would be false of each: a human typed a `human` value, an older system
// holds a `migration` one, a `connector` value came out of an API verbatim,
// and a `rule` value was computed by code somebody wrote. Calling any of them
// AI-extracted is exactly the mislabelling this badge exists to prevent.
function ExtractedMark({ receipt }: Readonly<{ receipt: Receipt }>) {
  const t = useT();
  if (receipt.source_kind !== "site_read" || receipt.last_verified_at) {
    return null;
  }
  return (
    <Badge
      job="category"
      tone="ai"
      detail={t("co.evidence.extractedUnconfirmed")}
    >
      {t("aiBadge.unconfirmed")}
    </Badge>
  );
}

// Previous / next through the list the citing card owns.
//
// Rendered only when that card offered an ordering. A drawer that drew arrows
// for a card with no order would step through nothing, and one that guessed an
// order would step somewhere the reader cannot predict.
function EvidenceSteps({
  onStep,
}: Readonly<{ onStep?: (direction: -1 | 1) => void }>) {
  const t = useT();
  if (!onStep) {
    return null;
  }
  return (
    <div className="co-evidence-steps">
      <Button onClick={() => onStep(-1)}>{t("co.evidence.previous")}</Button>
      <Button onClick={() => onStep(1)}>{t("co.evidence.next")}</Button>
    </div>
  );
}

/**
 * isFollowable reports whether a recorded URL may become a link.
 *
 * `source_url` is a plain text column written by the site-read pipeline from
 * pages we crawled, and nothing on the write path constrains its scheme. React
 * does not sanitize `href`, so a `javascript:` value stored there would run on
 * click — a scraped page choosing what our UI executes.
 *
 * Anything that is not http or https still RENDERS, as text. The reader is
 * being shown where a claim came from, and hiding an odd-looking source would
 * withhold exactly the thing they opened this to see.
 */
function isFollowable(url: string): boolean {
  try {
    const scheme = new URL(url).protocol;
    return scheme === "http:" || scheme === "https:";
  } catch {
    // Not a URL this browser can parse is not one it should be asked to open.
    return false;
  }
}

// The identifying fields a receipt names, in the reader's words. A field none
// of these names reads as the History tab names it.
const EVIDENCE_FIELD_WORDS: Readonly<Record<string, MessageKey>> = {
  source_url: "co.evidence.field.source_url",
  excerpt: "co.evidence.field.excerpt",
  actor: "co.evidence.field.actor",
  connector: "co.evidence.field.connector",
  import: "co.evidence.field.import",
  produced_by: "co.evidence.field.produced_by",
};

function evidenceFieldWord(name: string, t: Translator): string {
  const key = EVIDENCE_FIELD_WORDS[name];
  return key ? t(key) : historyFieldLabel(name, t);
}

/** The identifying fields this provenance kind owes, rendered as given. */
function EvidenceIdentity({
  identity,
}: Readonly<{ identity?: Record<string, unknown> }>) {
  const t = useT();
  if (!identity) {
    return null;
  }
  const entries = Object.entries(identity).filter(
    ([, value]) => typeof value === "string" && value !== "",
  );
  if (entries.length === 0) {
    return null;
  }
  return (
    <dl className="co-evidence-identity">
      {entries.map(([name, value]) => (
        <div key={name}>
          <dt>{evidenceFieldWord(name, t)}</dt>
          <dd>
            {name === "source_url" && isFollowable(String(value)) ? (
              <a href={String(value)} target="_blank" rel="noreferrer">
                {String(value)}
              </a>
            ) : (
              String(value)
            )}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * Read and confirmed are shown as two lines, never merged. They are different
 * assurances: one says a machine fetched this and it still said so, the other
 * says a contact looked at it and agreed.
 */
function EvidenceTimes({
  retrievedAt,
  lastVerifiedAt,
  locale,
}: Readonly<{
  retrievedAt?: string | null;
  lastVerifiedAt?: string | null;
  locale: Locale;
}>) {
  const t = useT();
  const readerZone = useViewerZone();
  return (
    <>
      {retrievedAt && (
        <p className="co-evidence-line">
          {t("co.evidence.retrievedAt", {
            when: formatDateTimeAbbrev(retrievedAt, locale, readerZone),
          })}
        </p>
      )}
      {lastVerifiedAt && (
        <p className="co-evidence-line">
          {t("co.evidence.verifiedAt", {
            when: formatDateTimeAbbrev(lastVerifiedAt, locale, readerZone),
          })}
        </p>
      )}
    </>
  );
}
