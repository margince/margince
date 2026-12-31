// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { useUnsavedGuard } from "../../components/unsaved";
import { Button, Skeleton, TextInput } from "../../design-system/atoms";
import { Chapter } from "../../design-system/chapter";
import { ErrorLine } from "../../design-system/errorline";
import { IconAction } from "../../design-system/iconaction";
import { Check, Plus, X } from "../../design-system/icons";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import {
  SiteReadAnswer,
  SiteReadNotice,
  SiteReadVerb,
  useLatestSiteRead,
} from "./companydeepread";
import { useRefreshAfterSiteRead } from "./companydeepread.refresh";
import { useFactActs } from "./companyfactacts";
import { AddFactDialog, stateable, useAddFact } from "./companyfactadd";
import { FactsCard, FactsPending, useFactView } from "./companyfactcard";
import { FactDialogs } from "./companyfactdialogs";
import { factElement } from "./companyfactfocus";
import { useCompanyFacts } from "./companyfacts.query";
import { isTechnicalFact } from "./companytechnical";
import { companyWebsite } from "./companywebsite";
import "./companyfacts.css";

type Company = components["schemas"]["Company"];

/**
 * The facts a website read found and a colleague stated, one row per kind. A
 * technical fact is left out, because the record-keeping chapter shows it.
 */
export function FactsChapter({
  company,
  canEdit,
  onOpenHistory,
}: Readonly<{
  company: Company;
  canEdit: boolean;
  onOpenHistory?: () => void;
}>) {
  const t = useT();
  const stored = useCompanyFacts(company.id);
  const latest = useLatestSiteRead(company.id);
  useRefreshAfterSiteRead(company, latest.data);
  const view = useFactView();
  const status = useRef<HTMLParagraphElement>(null);
  const { acts, said, asks } = useFactActs({ company, anchor: status });
  const [adding, setAdding] = useState(false);
  const added = useRef<string>(null);
  const website = companyWebsite(company);
  const facts = (stored.data ?? []).filter((fact) => !isTechnicalFact(fact));
  const notice = latest.data ? <SiteReadNotice report={latest.data} /> : null;
  return (
    <Chapter
      id="co-facts"
      title={t("co.chapter.facts")}
      answer={<ReadAnswer latest={latest} website={website} />}
      action={
        canEdit ? (
          <div className="co-fact-actions">
            {(website || latest.data) && (
              <SiteReadVerb companyId={company.id} />
            )}
            <Button
              onClick={() => {
                added.current = null;
                setAdding(true);
              }}
            >
              <Plus aria-hidden="true" />
              {t("co.facts.add")}
            </Button>
          </div>
        ) : undefined
      }
    >
      {stored.isPending ? (
        <FactsPending notice={notice} />
      ) : (
        <>
          {stored.data === undefined && notice}
          <QueryStates query={stored} pendingLabel={t("co.chapter.facts")} keep>
            <FactsCard
              facts={facts}
              notice={notice}
              view={view}
              canEdit={canEdit}
              acts={acts}
              onOpenHistory={onOpenHistory}
            />
          </QueryStates>
        </>
      )}
      <p className="sr-only" role="status" ref={status}>
        {said}
      </p>
      {canEdit && <FactDialogs company={company} acts={acts} asks={asks} />}
      {canEdit && (
        <AddFactDialog
          open={adding}
          company={{ id: company.id, is_anchor: company.is_anchor ?? false }}
          onClose={() => setAdding(false)}
          onAdded={(fact) => {
            added.current = fact.id;
            view.reveal(fact);
          }}
          returnFocusTo={() =>
            (added.current && factElement(status.current, added.current)) ||
            null
          }
        />
      )}
    </Chapter>
  );
}

function ReadAnswer({
  latest,
  website,
}: Readonly<{
  latest: ReturnType<typeof useLatestSiteRead>;
  website?: string;
}>) {
  const t = useT();
  if (latest.data === undefined) {
    return latest.isError ? (
      <ErrorLine
        inline
        error={latest.error}
        actions={
          <Button variant="link" onClick={() => latest.refetch()}>
            {t("common.retry")}
          </Button>
        }
      />
    ) : (
      <Skeleton inline width="16rem" label={t("common.loading")} />
    );
  }
  return <SiteReadAnswer website={website} report={latest.data} />;
}

/** One stated value of a kind the surrounding row already names. */
export function AddFactForm({
  companyId,
  anchor,
  only,
  onDone,
}: Readonly<{
  companyId: string;
  anchor: boolean;
  /** The kind, as `category:field`. */
  only: string;
  onDone: () => void;
}>) {
  const t = useT();
  const valueId = useId();
  const [value, setValue] = useState("");
  const add = useAddFact();
  const chosen = stateable(only);
  useUnsavedGuard(value.trim() !== "");
  return (
    <div className="co-facts-add">
      <label className="sr-only" htmlFor={valueId}>
        {t("co.facts.addValue")}
      </label>
      <TextInput
        id={valueId}
        value={value}
        placeholder={t("co.facts.addValue")}
        onChange={(event) => setValue(event.target.value)}
      />
      <IconAction
        label={t("co.facts.addSave")}
        icon={<Check aria-hidden />}
        variant="primary"
        pending={add.isPending}
        reason={value.trim() ? undefined : t("co.facts.addIncomplete")}
        onClick={() => {
          if (!chosen) return;
          add.mutate(
            {
              company: { id: companyId, is_anchor: anchor },
              ...chosen,
              value,
            },
            { onSuccess: onDone },
          );
        }}
      />
      <IconAction
        label={t("co.facts.addCancel")}
        icon={<X aria-hidden />}
        onClick={onDone}
      />
      <ErrorLine inline error={add.error} />
    </div>
  );
}
