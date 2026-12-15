// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { Clock, Minus, TriangleAlert, X } from "lucide-react";
import { Badge, Button } from "../design-system/atoms";
import { Checklist, ChecklistStep } from "../design-system/checklist";
import { WriteRefused } from "../design-system/querystates";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { checkMetaApp, type MetaAppCheck } from "../lib/oauth-app";

type Line = MetaAppCheck["lines"][number];

// A line is an answer, not a step in order, so its mark is a glyph in place of
// a number: a tick for passed, and these for the rest.
const GLYPH_SIZE = 14;

// What each check is called when it passed and when it did not. A line that
// did not run takes the neutral name, so its badge alone gives the result.
const LINE_COPY: Readonly<
  Record<
    string,
    Readonly<{
      passed: MessageKey;
      unchecked: MessageKey;
      missing?: MessageKey;
      missingHelp?: MessageKey;
    }>
  >
> = {
  app_secret: {
    passed: "oauthApp.metaCheck.pairPassed",
    unchecked: "oauthApp.metaCheck.pairUnchecked",
    missing: "oauthApp.metaCheck.pairFailed",
    missingHelp: "oauthApp.metaCheck.pairFailedHelp",
  },
  webhook_messages: {
    passed: "oauthApp.metaCheck.messages",
    unchecked: "oauthApp.metaCheck.messages",
    missing: "oauthApp.metaCheck.messagesFailed",
    missingHelp: "oauthApp.metaCheck.messagesFailedHelp",
  },
  webhook_smb_message_echoes: {
    passed: "oauthApp.metaCheck.echoes",
    unchecked: "oauthApp.metaCheck.echoes",
    missing: "oauthApp.metaCheck.echoesWarning",
    missingHelp: "oauthApp.metaCheck.echoesWarningHelp",
  },
  signup_configuration: {
    passed: "oauthApp.metaCheck.signup",
    unchecked: "oauthApp.metaCheck.signup",
  },
};

function CheckLine({
  line,
  appName,
}: Readonly<{ line: Line; appName: string | null | undefined }>) {
  const t = useT();
  const copy = LINE_COPY[line.check];
  // A check a newer server added has no words here yet; leaving it out says
  // nothing false about the lines this client knows.
  if (copy === undefined) return null;
  switch (line.result) {
    case "passed":
      return (
        <ChecklistStep
          state="done"
          title={t(copy.passed)}
          caption={
            line.check === "app_secret" && appName
              ? t("oauthApp.metaCheck.appName", { name: appName })
              : undefined
          }
        />
      );
    case "failed":
    case "warning":
      return (
        <ChecklistStep
          state="open"
          glyph={
            line.result === "failed" ? (
              <X size={GLYPH_SIZE} />
            ) : (
              <TriangleAlert size={GLYPH_SIZE} />
            )
          }
          title={t(copy.missing ?? copy.unchecked)}
          caption={copy.missingHelp && t(copy.missingHelp)}
          action={
            line.result === "failed" ? (
              <Badge job="status" tone="danger">
                {t("oauthApp.metaCheck.failed")}
              </Badge>
            ) : (
              <Badge job="status" tone="warning">
                {t("oauthApp.metaCheck.warning")}
              </Badge>
            )
          }
        />
      );
    case "at_first_signup":
      return (
        <ChecklistStep
          state="waiting"
          glyph={<Clock size={GLYPH_SIZE} />}
          waitingLabel={t("oauthApp.metaCheck.atSignup")}
          title={t(copy.unchecked)}
          caption={t("oauthApp.metaCheck.signupHelp")}
        />
      );
    default:
      // `not_run`, and a result a newer server added: neither says the value
      // is right, so the line waits for another check.
      return (
        <ChecklistStep
          state="waiting"
          glyph={<Minus size={GLYPH_SIZE} />}
          waitingLabel={t("oauthApp.metaCheck.notRun")}
          title={t(copy.unchecked)}
        />
      );
  }
}

/**
 * What Meta said about the stored Meta app, one line per check. A line Meta
 * did not answer for waits with "Not run", and a note says why. A refused
 * secret skips the later lines itself, so it needs no note.
 */
export function MetaAppCheckLines({
  check,
}: Readonly<{ check: MetaAppCheck }>) {
  const t = useT();
  const secretRefused = check.lines.some(
    (line) => line.check === "app_secret" && line.result === "failed",
  );
  const unanswered =
    !secretRefused && check.lines.some((line) => line.result === "not_run");
  return (
    <>
      <Checklist label={t("oauthApp.metaCheck.label")}>
        {check.lines.map((line) => (
          <CheckLine key={line.check} line={line} appName={check.appName} />
        ))}
      </Checklist>
      {unanswered && (
        <p className="t-caption">{t("oauthApp.metaCheck.notRunHelp")}</p>
      )}
    </>
  );
}

/**
 * The setup drawer's last step: the stored app checked with Meta. It runs when
 * the drawer opens on a stored app and again after every save, which `round`
 * counts. Before the first save it says when it will run.
 */
export function MetaAppCheckStep({
  stored,
  round,
}: Readonly<{ stored: boolean; round: number }>) {
  const t = useT();
  // A query, so a save's new round runs the check once; nothing keeps an
  // answer for the next time the drawer opens.
  const check = useQuery({
    queryKey: ["meta-app-check", round],
    queryFn: checkMetaApp,
    enabled: stored,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  if (!stored) {
    return (
      <ChecklistStep
        state="open"
        title={t("oauthApp.drawer.meta.checkTitle")}
        caption={t("oauthApp.drawer.meta.checkBody")}
      />
    );
  }
  return (
    <ChecklistStep state="open" title={t("oauthApp.drawer.meta.checkTitle")}>
      <div className="form-stack">
        {check.isFetching && <p>{t("oauthApp.metaCheck.checking")}</p>}
        {check.data !== undefined && !check.isError && (
          <MetaAppCheckLines check={check.data} />
        )}
        <WriteRefused
          titleKey="oauthApp.metaCheck.notAsked"
          error={check.isError ? check.error : null}
        />
        <div>
          <Button
            pending={check.isFetching}
            busyLabel={t("oauthApp.metaCheck.checking")}
            onClick={() => void check.refetch()}
          >
            {t("connectors.check.again")}
          </Button>
        </div>
      </div>
    </ChecklistStep>
  );
}
