// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { api, CACHE_ANSWER_GRACE_MS } from "../../api/client";
import type { components } from "../../api/schema";
import {
  type BriefSentence,
  type OpenReceipt,
  SentenceList,
} from "../../components/citations";
import { Badge, Button } from "../../design-system/atoms";
import {
  ModelWorkError,
  useConnectAiGate,
} from "../../design-system/connectai";
import { ErrorLine } from "../../design-system/errorline";
import { PanelBody } from "../../design-system/panel";
import { useWaitedWhile } from "../../design-system/waited";
import { useT } from "../../i18n";
import { useInstallationSetup } from "../../lib/installation-setup-query";
import { unwrap } from "../../lib/problem";
import { AssemblyStamp } from "./companyassembly";
import "./companyprofilechapter.css";

type Dossier = components["schemas"]["CompanyDossier"];
type SectionKind = Dossier["sections"][number]["kind"];

// A full record, so a kind the contract gains fails to compile here.
const KNOWN_KINDS: Readonly<Record<SectionKind, true>> = {
  summary: true,
  products_services: true,
  markets: true,
  buying_center: true,
  differentiation: true,
  firmographics: true,
};

function dossierKey(companyId: string) {
  return ["company-dossier", companyId] as const;
}

/**
 * The company's own overview and the verb that writes it again. Only a model's
 * text is a summary: what a rule puts together repeats the fields below it.
 */
export function useDossier(companyId: string) {
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: dossierKey(companyId),
    queryFn: async () =>
      unwrap(
        await api.GET("/companies/{id}/dossier", {
          params: { path: { id: companyId } },
        }),
      ),
  });
  const rewrite = useMutation({
    mutationFn: async (vars: Readonly<{ companyId: string }>) =>
      unwrap(
        await api.POST("/companies/{id}/dossier", {
          params: { path: { id: vars.companyId } },
        }),
      ),
    onSuccess: (data, vars) =>
      queryClient.setQueryData(dossierKey(vars.companyId), data),
  });
  const readable = readableDossier(query.data);
  const summary =
    readable?.generated_by === "model" &&
    readable.sections.some((section) => section.sentences.length > 0)
      ? readable
      : undefined;
  return {
    companyId,
    pending: query.isPending,
    failed: query.isError || (query.isSuccess && readable === undefined),
    summary,
    rewrite,
  };
}

type DossierRead = ReturnType<typeof useDossier>;

// Checked section by section, so a payload of another version reads as one
// that failed to load and not as a company nobody described.
function readableDossier(written: Dossier | undefined): Dossier | undefined {
  return written &&
    Array.isArray(written.sections) &&
    typeof written.generated_by === "string" &&
    typeof written.generated_at === "string" &&
    written.sections.every(
      (section) =>
        section?.kind in KNOWN_KINDS && Array.isArray(section.sentences),
    )
    ? written
    : undefined;
}

// The sections order the text; they read as one passage with its sources once
// underneath, not as a bubble per sentence.
function asOnePassage(summary: Dossier): BriefSentence {
  const sentences = summary.sections.flatMap((section) => section.sentences);
  return {
    text: sentences.map((sentence) => sentence.text).join(" "),
    evidence: sentences.flatMap((sentence) => sentence.evidence),
  };
}

/** Writes the summary, or writes it again. Absent while no AI is connected. */
export function DossierVerb({ dossier }: Readonly<{ dossier: DossierRead }>) {
  const t = useT();
  const setup = useInstallationSetup();
  const gate = useConnectAiGate(useId());
  // A stored summary answers inside the grace; past it, the read is writing one.
  const writing = useWaitedWhile(dossier.pending, CACHE_ANSWER_GRACE_MS);
  if (setup.isPending || gate.reasonId !== undefined) {
    return null;
  }
  return (
    <Button
      variant="aiQuiet"
      pending={dossier.pending || dossier.rewrite.isPending}
      busyLabel={
        writing || dossier.rewrite.isPending
          ? t("co.profile.writingSummary")
          : undefined
      }
      onClick={() => dossier.rewrite.mutate({ companyId: dossier.companyId })}
    >
      {t(
        dossier.summary
          ? "co.profile.rewriteSummary"
          : "co.profile.writeSummary",
      )}
    </Button>
  );
}

/** The summary a model wrote, with its age and sources. Draws nothing without one. */
export function DossierSummary({
  dossier,
  ...opens
}: Readonly<{
  dossier: DossierRead;
  // The page's own names for the records the text cites.
  nameOf?: (entityType: string, entityId: string) => string | undefined;
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  onOpenEmail?: (activityId: string) => void;
}>) {
  const t = useT();
  const { summary, rewrite, failed } = dossier;
  const outcome = rewrite.data;
  // A press that leaves no summary on screen must not look like nothing happened.
  const wroteNone = outcome !== undefined && summary === undefined;
  if (!summary && !rewrite.error && !failed && !wroteNone) {
    return null;
  }
  return (
    <PanelBody>
      <div className="co-summary">
        {summary && (
          <>
            <SentenceList
              {...opens}
              sentences={[asOnePassage(summary)]}
              kind="summary"
              citations="collected"
            />
            <div className="co-summary-meta">
              {summary.needs_refresh && (
                <Badge tone="warning">{t("co.dossier.stale")}</Badge>
              )}
              <AssemblyStamp
                at={summary.generated_at}
                servedFrom={summary.served_from}
              />
            </div>
          </>
        )}
        {rewrite.error ? (
          <ModelWorkError error={rewrite.error} />
        ) : (
          (failed || wroteNone) && (
            <ErrorLine>
              {t(
                failed
                  ? "co.dossier.unavailable"
                  : "co.profile.noSummaryWritten",
              )}
            </ErrorLine>
          )
        )}
      </div>
    </PanelBody>
  );
}
