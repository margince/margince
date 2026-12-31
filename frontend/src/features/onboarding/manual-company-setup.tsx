// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import {
  CompanyFieldInput,
  type CompanyInput,
  missingCompanyFields,
  REQUIRED_FIELDS,
  trimCompanyInput,
} from "../../components/companyprofilefields";
import { Button } from "../../design-system/atoms";
import { Eyebrow } from "../../design-system/eyebrow";
import { ArrowRight, ShieldCheck } from "../../design-system/icons";
import { Panel, PanelBody } from "../../design-system/panel";
import { WriteRefused } from "../../design-system/querystates";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import { companyRefusal, storeCompany } from "../../lib/installationcompany";
import { fromHere } from "../../lib/navigatefrom";
import { unwrap } from "../../lib/problem";

const EMPTY_COMPANY_INPUT: CompanyInput = {
  display_name: "",
  website: "",
  offer_summary: "",
  icp: "",
};

/**
 * First run below the `onboarding` rollout stage. It saves the same profile
 * with the same minimum, without the five-step journey.
 */
export function ManualCompanySetup() {
  const t = useT();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const [form, setForm] = useState<CompanyInput>(EMPTY_COMPANY_INPUT);
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const save = useMutation({
    mutationFn: async (body: CompanyInput) => {
      return unwrap(await api.PUT("/company", { body }));
    },
    onError: (error) => faults.show(companyRefusal(error, t).byField),
    onMutate: fromHere,
    // Replacing: the first-run form is spent once the profile exists.
    onSuccess: (profile, _vars, from) => {
      storeCompany(queryClient, profile);
      from.navigateReplacing({ screen: "home" });
    },
  });
  return (
    // The heading is the panel's own title rather than a bare h2: preflight
    // leaves an unclassed heading at body size.
    <div className="wrap narrow">
      <Panel
        tone="accent"
        title={
          <>
            <ShieldCheck aria-hidden size={16} />
            {t("settings.companyManualTitle")}
          </>
        }
        actions={
          <Button
            variant="primary"
            pending={save.isPending}
            onClick={() => {
              if (faults.show(missingCompanyFields(form, t, locale))) {
                save.reset();
                return;
              }
              save.mutate(trimCompanyInput(form));
            }}
          >
            {t("settings.companyCreateWorkspace")} <ArrowRight aria-hidden />
          </Button>
        }
      >
        <PanelBody className="form-stack">
          <Eyebrow>{t("settings.companyManualKicker")}</Eyebrow>
          <p>{t("settings.companyManualSub")}</p>
          <div className="form-stack" ref={faultsRoot}>
            {REQUIRED_FIELDS.map((field) => (
              <CompanyFieldInput
                key={field}
                field={field}
                form={form}
                faults={faults}
                onChange={setForm}
              />
            ))}
          </div>
          <WriteRefused
            titleKey="settings.companySaveFailed"
            message={companyRefusal(save.error, t).rest}
          />
        </PanelBody>
      </Panel>
    </div>
  );
}
