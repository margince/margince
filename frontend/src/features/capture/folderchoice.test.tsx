// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { StoryProviders } from "../../testing/story-utils";
import { FolderChoice } from "./folderchoice";

afterEach(cleanup);

const folders = [
  { id: "f-1", path: "Customers", message_count: 12 },
  { id: "f-2", path: "Customers/Acme", message_count: 3 },
];

// Holds the pick the way the card does, so each click reads what the last made.
function Stateful({
  first,
  onChange,
}: Readonly<{ first: string[]; onChange: (ids: string[]) => void }>) {
  const [picked, setPicked] = useState(first);
  return (
    <StoryProviders>
      <FolderChoice
        folders={folders}
        picked={picked}
        disabled={false}
        onChange={(ids) => {
          setPicked(ids);
          onChange(ids);
        }}
      />
    </StoryProviders>
  );
}

it("adds a ticked folder to the pick and drops an unticked one", async () => {
  const user = userEvent.setup();
  const onChange = vi.fn();
  render(<Stateful first={["f-1"]} onChange={onChange} />);
  await user.click(screen.getByRole("checkbox", { name: /Acme/ }));
  expect(onChange).toHaveBeenLastCalledWith(["f-1", "f-2"]);
  await user.click(screen.getByRole("checkbox", { name: /Customers \(/ }));
  expect(onChange).toHaveBeenLastCalledWith(["f-2"]);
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

it("says the list is cut short when the walk stopped early", () => {
  render(
    <StoryProviders>
      <FolderChoice
        folders={folders}
        partial
        picked={[]}
        disabled={false}
        onChange={vi.fn()}
      />
    </StoryProviders>,
  );
  expect(screen.getByRole("status")).toHaveTextContent(/cut short/);
});

it("shows a failed listing with a retry instead of drawing nothing", async () => {
  const user = userEvent.setup();
  const onRetry = vi.fn();
  render(
    <StoryProviders>
      <FolderChoice
        folders={[]}
        failed
        onRetry={onRetry}
        picked={[]}
        disabled={false}
        onChange={vi.fn()}
      />
    </StoryProviders>,
  );
  expect(screen.getByRole("alert")).toHaveTextContent(/could not be loaded/);
  await user.click(screen.getByRole("button", { name: "Try again" }));
  expect(onRetry).toHaveBeenCalledTimes(1);
});

it("keeps the retry button while a retry runs, disabled", () => {
  render(
    <StoryProviders>
      <FolderChoice
        folders={[]}
        retrying
        picked={[]}
        disabled={false}
        onChange={vi.fn()}
      />
    </StoryProviders>,
  );
  expect(screen.getByRole("button", { name: "Try again" })).toBeDisabled();
});
