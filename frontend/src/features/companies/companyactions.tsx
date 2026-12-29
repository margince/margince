// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useAddedNotice } from "../../components/addednotice";
import { CreateAction } from "../../components/create";
import { NewDealAction } from "../../components/newdealaction";
import { useProjectCreateForm } from "../../components/projectcreateform";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";

/**
 * The Deals tab's verb. The reader stays on the company and is told what was
 * added, with a way to open it. A deal made from a project still opens.
 */
export function CompanyNewDealAction(
  props: Readonly<{ companyId: string; companyName: string }>,
) {
  const added = useAddedNotice();
  return (
    <NewDealAction
      {...props}
      onCreated={(deal) => added(deal.name, { screen: "deals", id: deal.id })}
    />
  );
}

/**
 * NewProjectAction opens a project on THIS company.
 *
 * The company is not a field, for the same reason the deal's is not: the rep is
 * standing on the record, and the one value they could get wrong is the one
 * they do not have to give.
 *
 * The owner is not a field either. The server stamps the creator, and the only
 * choices a create form could offer resolve to the creator anyway; reassigning
 * is an edit, on the project's own page.
 */
export function NewProjectAction({
  companyId,
  companyName,
}: Readonly<{ companyId: string; companyName: string }>) {
  // The project grant and the seat, not the company's own writability: the
  // write lands on a new project, and the company is only named on it.
  const canCreate = useCanWrite("project", "create");
  return canCreate ? (
    <NewProjectDialog companyId={companyId} companyName={companyName} />
  ) : null;
}

// Mounted only behind the grant, so a reader who may not create a project
// never reads the project custom-field catalog the form carries.
function NewProjectDialog({
  companyId,
  companyName,
}: Readonly<{ companyId: string; companyName: string }>) {
  const t = useT();
  const form = useProjectCreateForm({ pinned: companyId });
  const added = useAddedNotice();
  return (
    <CreateAction
      label={t("co.project.new", { name: companyName })}
      requires={{ object: "project", action: "create" }}
      // The record that offered the verb is the record that has to show the
      // project.
      invalidate="company360"
      screen="projects"
      create={form.create}
      onValuesChange={form.onValuesChange}
      fields={form.fields}
      aboutId={companyId}
      stay
      onCreated={(project) =>
        added(project.name, { screen: "projects", id: project.id })
      }
    />
  );
}
