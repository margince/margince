// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../design-system/button";
import { Callout } from "../design-system/callout";
import { ErrorLine } from "../design-system/errorline";
import { formatDateAbbrev } from "../format/format";
import { useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import {
  type GrantChoice,
  grantStanding,
  homeStanding,
  useAgentGrants,
  useSetAgentGrant,
} from "../lib/overnight-grant";
import { problemMessageOf } from "../lib/problem";
import { useViewerZone } from "../lib/viewerzone";

type Stopped = Readonly<{
  what: Pick<GrantChoice, "brief" | "home">;
  title: MessageKey;
  body: MessageKey;
  since: string;
}>;

function useStoppedPreparation(): Stopped | undefined {
  const grants = useAgentGrants().data;
  if (!grants) return undefined;
  const brief = grantStanding(grants).stoppedAt;
  const home = homeStanding(
    grants.find((grant) => grant.spec === "home_review"),
  ).stoppedAt;
  if (brief && home) {
    return {
      what: { brief: true, home: true },
      title: "overnightGrant.stoppedBothTitle",
      body: "overnightGrant.stoppedBoth",
      since: Date.parse(brief) < Date.parse(home) ? brief : home,
    };
  }
  if (brief) {
    return {
      what: { brief: true },
      title: "overnightGrant.stoppedBriefTitle",
      body: "overnightGrant.stoppedBrief",
      since: brief,
    };
  }
  return home
    ? {
        what: { home: true },
        title: "overnightGrant.stoppedHomeTitle",
        body: "overnightGrant.stoppedHome",
        since: home,
      }
    : undefined;
}

/** On Home: something the reader turned on is no longer prepared for them. It
 *  stays until they turn it on again or keep it off. */
export function OvernightStoppedBanner() {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const stopped = useStoppedPreparation();
  const answer = useSetAgentGrant();
  if (!stopped) return null;
  const pressed = answer.isPending ? answer.variables?.granted : undefined;
  return (
    <div className="appbanner">
      <Callout
        tone="warning"
        kind="standing"
        title={t(stopped.title)}
        actions={
          <>
            <Button
              variant="ghost"
              pending={pressed === false}
              disabled={pressed === true}
              onClick={() => answer.mutate({ ...stopped.what, granted: false })}
            >
              {t("overnightGrant.keepOff")}
            </Button>
            <Button
              variant="primary"
              pending={pressed === true}
              disabled={pressed === false}
              onClick={() => answer.mutate({ ...stopped.what, granted: true })}
            >
              {t("overnightGrant.turnOn")}
            </Button>
          </>
        }
      >
        <p>
          {t(stopped.body, {
            date: formatDateAbbrev(stopped.since, locale, zone),
          })}
        </p>
        {answer.isError && (
          <ErrorLine>{problemMessageOf(answer.error, t)}</ErrorLine>
        )}
      </Callout>
    </div>
  );
}
