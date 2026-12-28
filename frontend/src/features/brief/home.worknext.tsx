// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { Voice } from "../../design-system/voice";
import { VoiceBlock } from "../../design-system/voiceblock";
import { useT } from "../../i18n";
import { dealHref } from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import "./home.signals.css";

/**
 * The deals to work next, with a reason each. They show only when no deal needs
 * the reader, they are outside every count, and each is a plain line. An empty
 * list shows nothing at all.
 */
export function HomeWorkNext({
  items,
}: Readonly<{ items: HomeDeals["work_next"] }>) {
  const t = useT();
  if (!items || items.length === 0) return null;
  return (
    <>
      <Heading size="medium" className="home-worknext-title t-caption">
        {t("home.workNext.title")}
      </Heading>
      <ul className="home-worknext">
        {items.map((deal) => (
          <VoiceBlock
            key={deal.id}
            as="li"
            beside
            label={
              <span className="home-worknext-deal">
                <AppLink className="home-row-title" href={dealHref(deal)}>
                  {deal.name}
                </AppLink>
                {deal.company && (
                  <span className="home-row-context">{deal.company}</span>
                )}
              </span>
            }
          >
            <Voice inline>{deal.reason}</Voice>
          </VoiceBlock>
        ))}
      </ul>
    </>
  );
}
