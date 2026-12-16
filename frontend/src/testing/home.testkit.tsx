// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ToastProvider, ToastRegion } from "../design-system/toast";
import { BriefScreen } from "../features/brief/brief";
import { jsonResponse, render, stubApi } from "./brief.testkit";
import type { homeDeals } from "./home.fixtures";
import { SourceHost } from "./sourcehost";

/** Home with the toasts and source drawer its rows open. */
export const renderHome = () =>
  render(
    <ToastProvider>
      <SourceHost>
        <BriefScreen />
      </SourceHost>
      <ToastRegion />
    </ToastProvider>,
  );

/** Answers Home's one read with this day. */
export function answer(body: ReturnType<typeof homeDeals>) {
  return stubApi({ "GET /home/deals": () => jsonResponse(body) });
}
