// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { Chapter } from "../../design-system/chapter";
import { useT } from "../../i18n";
import { CompanyHoldSection } from "./companyhold";
import { CompanyProfileDetails } from "./companyprofiledetails";
import { useCompanyEditGate } from "./companyrail";
import { TechnicalProfilePanel } from "./companytechnical";
import { CompanyTriageSection } from "./companytriage";
import { useCompanyProfileFields } from "./evidenceverdict";

type Company = components["schemas"]["Company"];

/** Registration, technology and what the company's mail domain decides. */
export function RecordChapter({ company }: Readonly<{ company: Company }>) {
  const t = useT();
  const edit = useCompanyEditGate(company);
  const fields = useCompanyProfileFields(company.id);
  return (
    <Chapter
      id="co-record"
      title={t("contact.chapter.recordKeeping")}
      answer={t("co.chapter.recordAnswer")}
    >
      <CompanyProfileDetails
        company={company}
        edit={edit}
        fields={fields.data ?? []}
        fieldsLoaded={fields.data !== undefined}
        fieldsFailed={fields.isError}
      />
      <TechnicalProfilePanel companyId={company.id} />
      <CompanyHoldSection company={company} />
      <CompanyTriageSection companyId={company.id} />
    </Chapter>
  );
}
