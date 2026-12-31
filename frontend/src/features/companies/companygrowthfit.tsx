// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import type { OpenReceipt } from "../../components/citations";
import { AiTag } from "../../design-system/aitag";
import { AppLink } from "../../design-system/applink";
import { Badge, Button } from "../../design-system/atoms";
import { Chapter } from "../../design-system/chapter";
import {
  ConnectAiFirst,
  ModelWorkError,
  useConnectAiGate,
} from "../../design-system/connectai";
import { Heading } from "../../design-system/heading";
import { Panel, PanelBody } from "../../design-system/panel";
import { QueryStates } from "../../design-system/querystates";
import { Meter } from "../../design-system/readings";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { routeHash } from "../../lib/router";
import { settingsHref } from "../../lib/settingsrouting";
import { AssemblyStamp, AssemblyWait } from "./companyassembly";
import { useGrowthFit } from "./companygrowthfit.query";
import { ReassessOutcome, useReassess } from "./companygrowthfit.reassess";
import { GrowthFitInputs } from "./companygrowthfitinputs";
import { GrowthFitReasons, GrowthFitScores } from "./companygrowthfitreasons";
import "./companygrowthfit.css";

export { useGrowthFit } from "./companygrowthfit.query";

type GrowthFit = components["schemas"]["CompanyGrowthFit"];
type Company = components["schemas"]["Company"];
type Band = GrowthFit["band"];

const BAND_LABELS: Record<Band, MessageKey> = {
  strong: "co.growthFit.band.strong",
  moderate: "co.growthFit.band.moderate",
  weak: "co.growthFit.band.weak",
  // An abstention, never a low score.
  unknown: "co.growthFit.notAssessed",
};

const BAND_TONES: Partial<Record<Band, "success" | "warning">> = {
  strong: "success",
  weak: "warning",
};

export type FitOpens = Readonly<{
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  // Opens a cited message in the page's email drawer; see `Citations`.
  onOpenEmail?: (activityId: string) => void;
}>;

/** What holds the reading back. It decides the one sentence and the one action. */
type Cause =
  | "inputs"
  | "model"
  // Enough inputs and an AI, and still no assessment written.
  | "failed"
  // Judged against what our company sells before that was confirmed. A
  // confirmation makes the server judge again, so no verb is offered.
  | "offering"
  | "none";

function causeOf(fit: GrowthFit, aiMissing: boolean): Cause {
  if (fit.band !== "unknown") {
    return fit.next_step === "confirm_offering" ? "offering" : "none";
  }
  if (fit.next_step === "gather_inputs" || fit.next_step === "record_profile") {
    return "inputs";
  }
  return aiMissing || fit.next_step === "configure_model" ? "model" : "failed";
}

const ASSESS_VERBS: Partial<Record<Cause, MessageKey>> = {
  failed: "co.growthFit.assess",
  none: "co.growthFit.reassess",
};

/** How well the company fits what the team sells, and what the answer rests on. */
export function GrowthFitChapter({
  company,
  ...opens
}: Readonly<{ company: Company }> & FitOpens) {
  const t = useT();
  const fit = useGrowthFit(company.id);
  const gate = useConnectAiGate(`growth-fit-ai-${company.id}`);
  const assess = useReassess(company.id);
  const cause = fit.data && causeOf(fit.data, gate.reasonId !== undefined);
  const verb = cause && !gate.reasonId ? ASSESS_VERBS[cause] : undefined;
  return (
    <Chapter
      id="co-fit"
      title={t("co.growthFit.title")}
      answer={t("co.growthFit.answer")}
      action={
        verb && (
          <Button
            variant="aiQuiet"
            onClick={assess.reassess}
            pending={assess.pending}
            busyLabel={t("co.growthFit.reassessing")}
          >
            {t(verb)}
          </Button>
        )
      }
    >
      <Panel className="co-fit">
        {fit.data && cause ? (
          <GrowthFitReading
            fit={fit.data}
            company={company}
            cause={cause}
            {...opens}
          />
        ) : (
          <PanelBody>
            {fit.isPending ? (
              <AssemblyWait writing={t("co.growthFit.assembling")} lines={2} />
            ) : (
              <QueryStates
                query={fit}
                pendingLabel={t("co.growthFit.title")}
                failedLabel={t("co.growthFit.unavailable")}
              >
                {null}
              </QueryStates>
            )}
          </PanelBody>
        )}
        {/* Mounted before the answer, so a screen reader announces it when it
            fills in. A live region inserted with its text is often skipped. */}
        <div role="status">
          {assess.outcome && (
            <PanelBody>
              <ReassessOutcome
                outcome={assess.outcome}
                bandLabel={t(labelFor(BAND_LABELS, assess.outcome.band))}
              />
            </PanelBody>
          )}
        </div>
        {assess.error && (
          <PanelBody>
            <ModelWorkError error={assess.error} />
          </PanelBody>
        )}
      </Panel>
    </Chapter>
  );
}

function GrowthFitReading({
  fit,
  company,
  cause,
  ...opens
}: Readonly<{ fit: GrowthFit; company: Company; cause: Cause }> & FitOpens) {
  const gaps = (
    <GrowthFitInputs company={company} completeness={fit.data_completeness} />
  );
  if (fit.band === "unknown") {
    return (
      <PanelBody className="co-fit-verdict">
        <GrowthFitHead fit={fit} />
        <CauseLine fit={fit} cause={cause} />
        {gaps}
      </PanelBody>
    );
  }
  return (
    <>
      <PanelBody className="co-fit-verdict">
        <GrowthFitHead fit={fit} />
        <CauseLine fit={fit} cause={cause} />
      </PanelBody>
      <GrowthFitScores fit={fit} />
      <GrowthFitReasons fit={fit} {...opens} />
      {fit.data_completeness.present < fit.data_completeness.expected && (
        <PanelBody>{gaps}</PanelBody>
      )}
    </>
  );
}

function GrowthFitHead({ fit }: Readonly<{ fit: GrowthFit }>) {
  const t = useT();
  const { locale } = useLocale();
  const { present, expected } = fit.data_completeness;
  const label = t(labelFor(BAND_LABELS, fit.band));
  const judged = fit.band !== "unknown";
  return (
    <div className="co-fit-head">
      <Heading size="small" as="h3" className="co-fit-band">
        {judged ? <Badge tone={BAND_TONES[fit.band]}>{label}</Badge> : label}
      </Heading>
      {fit.generated_by === "model" && <AiTag />}
      <div className="co-fit-inputs">
        <div className="co-fit-meter">
          <Meter
            value={present}
            max={expected}
            flat
            dense
            label={t("co.growthFit.meterLabel")}
          />
        </div>
        {/* Both counts: "4 of 7" and "4 of 40" are different claims. */}
        <span>
          {t("co.growthFit.completeness", {
            present: formatNumber(present, locale),
            expected: formatNumber(expected, locale),
          })}
        </span>
      </div>
      {judged && (
        <AssemblyStamp at={fit.generated_at} servedFrom={fit.served_from} />
      )}
    </div>
  );
}

function CauseLine({ fit, cause }: Readonly<{ fit: GrowthFit; cause: Cause }>) {
  const said = useCauseWords(fit, cause);
  return said ? <p className="co-fit-cause">{said}</p> : null;
}

function useCauseWords(fit: GrowthFit, cause: Cause): ReactNode {
  const t = useT();
  const { locale } = useLocale();
  const { needed, expected } = fit.data_completeness;
  if (cause === "inputs") {
    return (
      needed &&
      t("co.growthFit.rule", {
        needed: formatNumber(needed, locale),
        expected: formatNumber(expected, locale),
      })
    );
  }
  if (cause === "model") {
    return <ConnectAiFirst />;
  }
  if (cause === "failed") {
    return t("co.growthFit.notWritten");
  }
  if (cause === "offering") {
    return (
      <>
        {fit.band_capped_reason
          ? t("co.growthFit.capped", { reason: fit.band_capped_reason })
          : t("co.growthFit.step.confirmOffering")}{" "}
        <AppLink href={routeHash(settingsHref("company", "profile"))}>
          {t("health.openCompanyProfile")}
        </AppLink>
      </>
    );
  }
  return (
    fit.band_capped_reason &&
    t("co.growthFit.capped", { reason: fit.band_capped_reason })
  );
}
