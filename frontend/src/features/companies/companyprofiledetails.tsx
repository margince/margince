// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ComponentProps } from "react";
import type { components } from "../../api/schema";
import { RELATIONSHIP_TYPE_LABELS } from "../../components/companylookups";
import { LinkedInChip } from "../../components/linkedinchip";
import { Skeleton } from "../../design-system/atoms";
import { Landmark, Link, MapPin, Tag } from "../../design-system/icons";
import { SurfaceState } from "../../design-system/surfacestate";
import { useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { type Edit, useRowBuilders } from "./companyrail";
import { SidecarFieldValue } from "./companyraildetails";
import { RecordRow } from "./companyrecordrow";
import { companyTypeLabel, useCompanyTypeDirectory } from "./companytypes";

type Company = components["schemas"]["Company"];
type ProfileField = components["schemas"]["CompanyProfileField"];

/**
 * The registration fields the record's side column does not draw, one row each,
 * set or not, so no value on the record becomes unreachable.
 */
export function CompanyProfileDetails({
  company,
  edit,
  fields,
  fieldsLoaded,
  fieldsFailed = false,
}: Readonly<{
  company: Company;
  edit: Edit;
  // The page's profile-fields read, so this and the profile chapter write
  // against one answer.
  fields: readonly ProfileField[];
  fieldsLoaded: boolean;
  fieldsFailed?: boolean;
}>) {
  const t = useT();
  // No reason on each value: the tab states it once, above the chapters.
  const { canEdit } = edit;
  const { text, compound } = useRowBuilders(company, { canEdit });
  const extensionTypes = useCompanyTypeDirectory().data?.data ?? [];
  // The in-place edit writes core's list only, so an extension's types are
  // shown beside it and stay as they are.
  const typeLabels = [
    ...(company.relationship_types ?? []).map((type) =>
      t(labelFor(RELATIONSHIP_TYPE_LABELS, type)),
    ),
    ...(company.extension_relationship_types ?? []).map((type) =>
      companyTypeLabel(type, extensionTypes),
    ),
  ];
  const legalName = text("legal_name", "create.legalName");
  const types = compound(
    "relationship_types",
    t("company.relationshipTypes"),
    typeLabels.length > 0 ? typeLabels.join(", ") : undefined,
  );
  const linkedin = text("linkedin_url", "create.linkedinUrl", {
    link: company.linkedin_url && (
      <LinkedInChip href={company.linkedin_url} name={company.display_name} />
    ),
  });
  const addressLabel = t("co.profileField.registered_address");
  return (
    <>
      <ValueRow icon={<Landmark />} title={t("create.legalName")}>
        {legalName.value}
      </ValueRow>
      <ValueRow icon={<MapPin />} title={addressLabel}>
        {fieldsLoaded ? (
          <SidecarFieldValue
            companyId={company.id}
            anchor={company.is_anchor === true}
            fields={fields}
            fieldsLoaded
            field="registered_address"
            label={addressLabel}
            placeholderKey="field.unset"
            canEdit={canEdit}
            readOnlyReason={undefined}
          />
        ) : fieldsFailed ? (
          <SurfaceState
            state="unavailable"
            emptyLabel={addressLabel}
            loadingLabel={addressLabel}
          >
            {null}
          </SurfaceState>
        ) : (
          <Skeleton width={240} label={addressLabel} />
        )}
      </ValueRow>
      <ValueRow icon={<Tag />} title={t("company.relationshipTypes")}>
        {/* A copy control on "Not set" would copy nothing. */}
        {canEdit || typeLabels.length > 0 ? types.value : t("field.unset")}
      </ValueRow>
      <ValueRow icon={<Link />} title={t("create.linkedin")}>
        {linkedin.value}
      </ValueRow>
    </>
  );
}

/** A row whose value, pencil and evidence mark share one line. */
function ValueRow({ children, ...row }: ComponentProps<typeof RecordRow>) {
  return (
    <RecordRow {...row}>
      <div className="co-record-line">{children}</div>
    </RecordRow>
  );
}
