// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { EntityRef } from "../../components/entityref";
import { RelationshipsTab } from "../../components/relationshiprows";
import { useSectionEdit } from "../../components/sectionedit";
import { Chapter } from "../../design-system/chapter";
import { EditableValue } from "../../design-system/editablevalue";
import { Building2, Network } from "../../design-system/icons";
import { Panel, PanelBody } from "../../design-system/panel";
import { useT } from "../../i18n";
import { GroupTotalsPanel } from "./companies.hierarchy";
import { useCompanyEdit } from "./companyrailedit";
import "./companyconnections.css";

type Company = components["schemas"]["Company"];

/** Who the company belongs to, who it is linked with, and what its group is worth. */
export function ConnectionsChapter({
  company,
  canEdit,
  refusedReasonId,
}: Readonly<{
  company: Company;
  canEdit: boolean;
  // The id of an archived company's sentence, which its relationship verbs
  // point at. A live company has none: most edges hang on a contact.
  refusedReasonId?: string;
}>) {
  const t = useT();
  return (
    <Chapter
      id="co-connections"
      title={t("co.chapter.connections")}
      answer={t("co.chapter.connectionsAnswer")}
    >
      <ParentCompany company={company} canEdit={canEdit} />
      <RelationshipsTab
        scope={{ company_id: company.id }}
        scopeWritable={canEdit}
        refusedReasonId={refusedReasonId}
        emptyGlyph={Network}
        title={t("co.connections.relationships")}
      />
      <GroupTotalsPanel key={company.id} companyId={company.id} />
    </Chapter>
  );
}

function ParentCompany({
  company,
  canEdit,
}: Readonly<{ company: Company; canEdit: boolean }>) {
  const t = useT();
  const label = t("history.field.parent_company_id");
  const parentId = company.parent_company_id;
  const change = useSectionEdit(useCompanyEdit(company, canEdit), {
    label,
    keys: ["parent_company_id"],
  });
  const parent = parentId ? <EntityRef kind="company" id={parentId} /> : null;
  return (
    <Panel>
      <PanelBody className="co-parent">
        <span className="co-parent-glyph" aria-hidden="true">
          <Building2 />
        </span>
        <span className="co-parent-label">{label}</span>
        <div className="co-parent-value">
          {change.edit ? (
            <EditableValue
              editLabel={t("inlineChoice.change", { field: label })}
              placeholder={t("co.connections.addParent")}
              link={parent !== null}
              onEdit={change.edit.onEdit}
            >
              {parent}
            </EditableValue>
          ) : (
            (parent ?? t("co.connections.noParent"))
          )}
        </div>
        {change.element}
      </PanelBody>
    </Panel>
  );
}
