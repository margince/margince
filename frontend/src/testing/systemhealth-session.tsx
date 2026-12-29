// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Suspense } from "react";
import { SettingsScreen, settingsAddress } from "../app/settings/settings";
import { Heading } from "../design-system/heading";
import { WorklistScreen } from "../features/worklist/worklist";
import { useT } from "../i18n";
import { useRoute } from "../lib/router";
import { useUrlParams } from "../lib/urlstate";
import { drawerOpen } from "../lib/worklistrouting";
import { ShellWindows } from "./shellwindows";

export function HealthSessionPage() {
  const route = useRoute();
  const t = useT();
  const [params] = useUrlParams();
  if (route.screen === "home" && drawerOpen(params))
    return (
      <ShellWindows>
        <WorklistScreen embedded />
      </ShellWindows>
    );
  return (
    <main>
      <header className="wrap">
        <div className="settings-stack">
          <Heading size="xlarge" as="h1">
            {t(
              route.id === "connections"
                ? "settings.tab.connections"
                : "settings.tab.system-health",
            )}
          </Heading>
        </div>
      </header>
      <Suspense fallback={null}>
        <SettingsScreen
          route={
            route.screen === "settings"
              ? route
              : { ...settingsAddress("system-health"), id2: route.id2 }
          }
        />
      </Suspense>
    </main>
  );
}
