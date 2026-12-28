// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { useId } from "react";
import type { components } from "../../api/schema";
import type { OpenReceipt } from "../../components/citations";
import { mapCompanyUpdate } from "../../components/companyform";
import { Callout } from "../../design-system/callout";
import { FieldGrid, FieldRow } from "../../design-system/fieldgrid";
import { InlineText } from "../../design-system/inlinetext";
import { Panel, PanelBody } from "../../design-system/panel";
import { useT } from "../../i18n";
import { TEXT_LIMITS } from "../../lib/textlimits_gen";
import { profileFieldLabel } from "./companies";
import { useLatestSiteRead } from "./companydeepread";
import { DossierPanel } from "./companydossier";
import { CompanyFactsPanel } from "./companyfactspanel";
import { CompanyProfileDetails } from "./companyprofiledetails";
import { useCompanyEditGate } from "./companyrail";
import { SidecarFieldRow } from "./companyraildetails";
import { useCompanyFieldSave } from "./companyrailedit";
import { useCompanyProfileFields } from "./evidenceverdict";

type Company = components["schemas"]["Company"];
type ProfileFieldKey = components["parameters"]["ProfileFieldKey"];

// The account's own story, in the order a rep reads it: what the company
// sells, who it sells to, and how the sale actually happens. These eleven
// fields have no column on `company` — the profile-field row IS the
// record of them — so every one is written through the same PATCH the rail's
// registration rows use.
//
// They were previously read-only: the tab listed whichever the crawl had
// found and offered a "correct" button beside each, which meant a field the
// crawl never produced could not be entered at all. The row is now the same
// editable row the rail draws, so an empty field reads as an invitation
// rather than as an absence with no remedy.
const NARRATIVE_FIELDS = [
  "offer_summary",
  "icp",
  "buying_center",
  "value_proposition",
  "usp",
  "customer_pains",
  "desired_outcomes",
  "buying_intents",
  "common_objections",
  "sales_motion",
  "history",
] as const satisfies readonly ProfileFieldKey[];

/**
 * CompanyProfileForm is the Profile tab's own body: the account's details as
 * one form, rather than the four collapsed sections this tab used to be.
 *
 * WHY A FORM AND NOT DISCLOSURES. Every section here describes the same
 * subject — this company, as the record holds it — so a reader looking for
 * one field had to guess which of four folds it was behind, open it, and
 * find that half the fields on the tab were not editable there anyway. The
 * genuinely editable ones lived in the record rail two tabs away. A record's
 * own fields belong in one place that can be read top to bottom.
 *
 * Write state comes from the rail's gate (`useCompanyEditGate`), so this tab
 * refuses where the rail does. The reason is drawn once at the top, for the
 * verbs a reader has not got and for those an archived company refuses.
 */
export function CompanyProfileForm({
  company,
  onOpenHistory,
  nameOf,
  onOpenRecord,
  onOpenReceipt,
  onOpenEmail,
  tools,
}: Readonly<{
  company: Company;
  // Opens the record's own history drawer, for a reader following an evidence
  // mark back to what changed.
  onOpenHistory?: () => void;
  // The dossier's own props, threaded straight from the page: this tab's copy
  // reads the same names and opens through the same receipt as the
  // overview's, so a chip cited in either place lands in the same drawer.
  nameOf?: (entityType: string, entityId: string) => string | undefined;
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  onOpenEmail?: (activityId: string) => void;
  // The account's own tooling — custom fields, group rollup, the site read,
  // the technical profile. Passed in rather than built here: they are the
  // caller's existing cards and this file has no business knowing what is in
  // the set.
  tools: ReactNode;
}>): ReactNode {
  const t = useT();
  const reasonId = useId();
  const { canEdit, reason } = useCompanyEditGate(company);
  const profileQuery = useCompanyProfileFields(company.id);
  const fields = profileQuery.data ?? [];
  const latestRead = useLatestSiteRead(company.id);
  const save = useCompanyFieldSave(company);

  return (
    <div className="co-tab-stack">
      {/* The account in prose, leading the tab the same way it leads the
          overview: what the account IS, before its fields and facts. The
          overview keeps its own copy so a reader who never opens this tab
          still meets it. */}
      <DossierPanel
        companyId={company.id}
        nameOf={nameOf}
        onOpenRecord={onOpenRecord}
        onOpenReceipt={onOpenReceipt}
        onOpenEmail={onOpenEmail}
      />
      {reason && (
        <Callout
          tone="info"
          kind="standing"
          // The sentence carries the id a refused control below points at, so
          // the heading IS the description rather than a copy of it.
          title={<span id={reasonId}>{reason}</span>}
        />
      )}
      <CompanyProfileDetails
        company={company}
        edit={{ canEdit, reason }}
        fields={fields}
        fieldsLoaded={profileQuery.isSuccess}
      />
      <Panel title={t("co.narrative.title")}>
        <PanelBody>
          <FieldGrid>
            {/* The account's own description: prose, so it reads here with
                the account's story rather than in the details column. */}
            {!repeatsDescription(
              "offer_summary",
              fields,
              company.description,
            ) && (
              <FieldRow label={t("co.description.label")}>
                <InlineText
                  label={t("co.description.label")}
                  value={company.description ?? ""}
                  placeholder={t("co.narrative.add")}
                  multiline
                  maxLength={TEXT_LIMITS.document}
                  canEdit={canEdit}
                  readOnlyReason={reason}
                  onSave={(next) =>
                    save(mapCompanyUpdate({ description: next }, {}))
                  }
                />
              </FieldRow>
            )}
            {NARRATIVE_FIELDS.map((field) => (
              <SidecarFieldRow
                key={field}
                companyId={company.id}
                anchor={company.is_anchor === true}
                fields={fields}
                // A pending or failed read is not the same claim as "this
                // field has no row": editing on that guess sends no If-Match
                // and overwrites a value the reader never saw.
                fieldsLoaded={profileQuery.isSuccess}
                field={field}
                // The label comes from the ONE vocabulary map
                // (PROFILE_FIELD_LABELS), not a second list here: a field
                // renamed there must not keep its old name on this tab.
                label={profileFieldLabel(field, t)}
                placeholderKey={emptyReason(latestRead.data?.status)}
                emptyKey={emptyReason(latestRead.data?.status)}
                canEdit={canEdit}
                readOnlyReason={reason}
                multiline
              />
            ))}
          </FieldGrid>
        </PanelBody>
      </Panel>
      {/* Facts are their own panel: many-valued, correctable one row at a
          time, and now addable and removable — which is a different act from
          stating a field, and needs the same write state this form derived. */}
      <CompanyFactsPanel
        companyId={company.id}
        anchor={company.is_anchor === true}
        canEdit={canEdit}
        archivedReasonId={company.archived_at ? reasonId : undefined}
        onOpenHistory={onOpenHistory}
      />
      {tools}
    </div>
  );
}

// Matching stored text appears once, with the offer's editor and evidence.
// A distinct description remains visible beside the offer.
export function repeatsDescription(
  field: (typeof NARRATIVE_FIELDS)[number],
  fields: readonly { field: string; value: string }[],
  description: string | null | undefined,
): boolean {
  const offer = fields.find((one) => one.field === field)?.value.trim();
  return field === "offer_summary" && !!offer && offer === description?.trim();
}

// An empty narrative field says why it is empty. A site read fills these
// fields from the website only and leaves out what the site does not state.
// So after a finished read, an empty field is one the site does not mention.
export function emptyReason(
  status: components["schemas"]["SiteReadReport"]["status"] | null | undefined,
): "co.narrative.notOnSite" | "co.narrative.notReadYet" {
  return status === "done" || status === "partial"
    ? "co.narrative.notOnSite"
    : "co.narrative.notReadYet";
}
