// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { StoryProviders } from "../../testing/story-utils";
import { FolderChoice } from "./folderchoice";

afterEach(cleanup);

const folders = [
  { id: "f-1", path: "Customers", message_count: 12 },
  { id: "f-2", path: "Customers/Acme", message_count: 3 },
];

function show(picked: string[], onChange = vi.fn()) {
  render(
    <StoryProviders>
      <FolderChoice
        folders={folders}
        picked={picked}
        disabled={false}
        onChange={onChange}
      />
    </StoryProviders>,
  );
  return onChange;
}

it("adds a ticked folder to the pick and drops an unticked one", async () => {
  const onChange = show(["f-1"]);
  await userEvent.click(screen.getByRole("checkbox", { name: /Acme/ }));
  expect(onChange).toHaveBeenLastCalledWith(["f-1", "f-2"]);
  await userEvent.click(
    screen.getByRole("checkbox", { name: /Customers ·|Customers \(/ }),
  );
  expect(onChange).toHaveBeenLastCalledWith([]);
});

it("draws nothing when the installation offers no folder", () => {
  const { container } = render(
    <StoryProviders>
      <FolderChoice
        folders={[]}
        picked={[]}
        disabled={false}
        onChange={vi.fn()}
      />
    </StoryProviders>,
  );
  expect(container).toBeEmptyDOMElement();
});
