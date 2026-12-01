// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { render } from "../../testing/settings.testkit";
import { installFetchStub, jsonResponse } from "../../testing/story-utils";
import { InternalMailFolders } from "./internalmailfolders";

const SOURCE = {
  connection_id: "connection-1",
  owner_user_id: "user-1",
  provider: "graph",
  generation: 1,
  account_label: "operations@demo.test",
  owner_name: "Ana Fischer",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("opens the mailbox's folder picker only once its button is pressed", async () => {
  installFetchStub({
    "GET /connectors/graph/containers": () =>
      jsonResponse({
        containers: [{ id: "operations", name: "Customer Operations" }],
        truncated: false,
      }),
  });
  const user = userEvent.setup();
  render(
    <InternalMailFolders
      source={SOURCE}
      values={[]}
      disabled={false}
      onChange={() => {}}
    />,
  );
  const legend = `${englishCopy["internalMail.folders"]}: operations@demo.test`;
  expect(screen.queryByRole("group", { name: legend })).toBeNull();

  await user.click(
    screen.getByRole("button", {
      name: englishCopy["internalMail.chooseFolders"],
    }),
  );
  expect(await screen.findByRole("group", { name: legend })).toBeVisible();
});
