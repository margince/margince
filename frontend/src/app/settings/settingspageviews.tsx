// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
import { PendingBody } from "../../design-system/atoms";
import { CardBoundary } from "../../design-system/cardboundary";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import type { Route } from "../../lib/router";
import type { SettingsPageId } from "../../lib/settingscatalog";

type PageAt = Readonly<{ tab: string; route?: Route }>;

// An import the browser refused. It keeps a refused module, so only a reload
// loads the code again; a card that threw while drawing retries in place.
class RefusedPageCode extends Error {}

const refusedCode = (error: unknown) => error instanceof RefusedPageCode;

function PageBoundary({ children }: Readonly<{ children: ReactNode }>) {
  return <CardBoundary reloadsOn={refusedCode}>{children}</CardBoundary>;
}

/** A lazy settings view whose refused import Retry answers with a reload. */
export function lazyPageCode<Props extends object>(
  load: () => Promise<{ default: (props: Props) => ReactNode }>,
) {
  return lazy(
    () =>
      load().catch((error: unknown) => {
        // The browser's words stay, so a stale build is still told apart.
        throw new RefusedPageCode(
          error instanceof Error ? error.message : String(error),
          { cause: error },
        );
      }),
    "complete",
    PageBoundary,
  );
}

/** One settings page whose code loads on its first visit, every tab at once. */
export function page<Parts>(
  load: () => Promise<Parts>,
  draw: (parts: Parts, at: PageAt) => ReactNode,
) {
  const View = lazyPageCode(async () => {
    const parts = await load();
    return { default: (at: PageAt) => draw(parts, at) };
  });
  // What one tab draws, as an element tree a test can walk without mounting.
  return Object.assign(View, {
    drawn: async (at: PageAt) => draw(await load(), at),
  });
}

/** What a page draws on `tab`; a tab the map does not name draws `first`. */
export function pick(
  tab: string,
  first: ReactNode,
  tabs: Readonly<Record<string, ReactNode>>,
): ReactNode {
  return Object.hasOwn(tabs, tab) ? tabs[tab] : first;
}

/** A page's body while its code arrives on the first visit; the frame stays. */
export function PageLoading({
  id,
  children,
}: Readonly<{ id: SettingsPageId; children: ReactNode }>) {
  const t = useT();
  return (
    <Suspense
      fallback={
        <PendingBody
          label={t("shell.pageLoading", {
            page: t(`settings.tab.${id}`),
          })}
          lines={6}
        />
      }
    >
      {children}
    </Suspense>
  );
}

// The pages settings.tsx does not list itself.
export const FOLDER_PAGE_VIEWS = {
  agents: page(
    () => import("./settings.aiaccess"),
    ({ AiAccessTab }, { route }) => <AiAccessTab subpage={route?.id2} />,
  ),

  // Each AI tab is its own address. The unsaved guard watches addresses, so it
  // sees a move between them, and each card claims it itself.
  models: page(
    () =>
      Promise.all([
        import("../../features/ai/ai-routing"),
        import("../../features/ai/ai-tasks"),
        import("../../features/settings/followupsettings"),
        import("../../features/ai/ai-price-sync"),
        import("../../features/ai/ai-provider-keys"),
        import("../../features/settings/aiinstructions"),
      ]),
    (
      [
        { AiRoutingCard },
        { AiTasksCard, TeamRulesCard },
        { PrivateMailRequestsCard },
        { ModelPricesCard },
        { AiProviderKeysCard },
        { AiWorkspaceInstructionsPanel },
      ],
      { tab },
    ) =>
      pick(tab, <AiProviderKeysCard />, {
        tiers: <AiRoutingCard />,
        tasks: (
          <>
            <AiTasksCard />
            <PrivateMailRequestsCard />
            <AiWorkspaceInstructionsPanel />
          </>
        ),
        prices: <ModelPricesCard />,
        rules: <TeamRulesCard />,
      }),
  ),

  // ---- members, teams, roles and seats ----
  members: page(
    () => import("../../features/settings/users-admin"),
    ({ UsersAdminCard }) => <UsersAdminCard />,
  ),
  // Its own page rather than a second card under members. Team Lead is
  // team-scoped, so this is also where an admin decides whose records a Team
  // Lead's membership hands over.
  teams: page(
    () => import("../../features/settings/users-access"),
    ({ TeamsCard }) => <TeamsCard />,
  ),
  // Who may merge a colleague's duplicate of a contact is a question of who may
  // change what.
  roles: page(
    () =>
      Promise.all([
        import("../../features/settings/roles-settings"),
        import("../../features/settings/sharedmergereviews"),
      ]),
    ([{ RolesSettings }, { SharedMergeReviewsCard }]) => (
      <>
        <RolesSettings />
        <SharedMergeReviewsCard />
      </>
    ),
  ),
  seats: page(
    () => import("../../features/settings/license"),
    ({ LicenseCard }) => <LicenseCard />,
  ),

  // ---- sales and data ----
  partners: page(
    () => import("../../features/settings/partnerstages"),
    ({ PartnerStagesCard }) => <PartnerStagesCard />,
  ),
  "web-forms": page(
    () => import("../../features/settings/webforms"),
    ({ WebFormsCard }) => <WebFormsCard />,
  ),

  // ---- compliance ----
  privacy: page(
    () => import("./settings.privacy"),
    ({ PrivacyLanes }, { tab }) => <PrivacyLanes tab={tab} />,
  ),
  jurisdiction: page(
    () =>
      Promise.all([
        import("../../features/settings/settings.jurisdiction"),
        import("../../features/settings/controllerparticulars"),
      ]),
    ([{ JurisdictionCard }, { ControllerParticularsCard }]) => (
      <>
        <JurisdictionCard />
        <ControllerParticularsCard />
      </>
    ),
  ),
  // Its own page: it answers to `audit_log`, where the privacy page answers to
  // consent and retention, and one reader can hold one without the other.
  audit: page(
    () => import("../../features/settings/settings-audit"),
    ({ AuditLogCard }) => <AuditLogCard />,
  ),

  // ---- system ----
  "system-health": page(
    () => import("../../features/settings/settings.systemhealth"),
    ({ SystemHealthPage }, { tab }) => <SystemHealthPage view={tab} />,
  ),
  configuration: page(
    () => import("../../features/settings/installation-configuration"),
    ({ InstallationConfigurationPage }) => <InstallationConfigurationPage />,
  ),
  // Its own page: a reindex, a queue reading and "empty the installation" were
  // three verbs on one screen, separated by nothing.
  reset: page(
    () => import("../../features/settings/settings.reset"),
    ({ ResetDataCard }) => <ResetDataCard />,
  ),
  about: page(
    () => import("../../features/settings/aboutpage"),
    ({ AboutPage }) => <AboutPage />,
  ),
};
