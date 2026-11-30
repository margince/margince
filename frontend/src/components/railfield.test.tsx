// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { FieldGrid, FieldRow } from "../design-system/fieldgrid";
import { OffsiteLink } from "../design-system/offsitelink";
import { pickOption } from "../design-system/select-testing";
import { StoryProviders } from "../testing/story-utils";
import type { CreateField } from "./create";
import { type RailEdit, RailField } from "./railfield";
import type { FieldRecord } from "./recordfieldtypes";

afterEach(cleanup);

const STAGES = [
  { value: "qualify", label: "Qualify" },
  { value: "proposal", label: "Proposal" },
  { value: "won", label: "Won" },
];

const FIELDS: CreateField[] = [
  { key: "name", labelText: "Name", required: true },
  { key: "stage", labelText: "Stage", type: "select", options: STAGES },
  { key: "website", labelText: "Website" },
];

function Rail({ canEdit = true }: Readonly<{ canEdit?: boolean }>) {
  const [record, setRecord] = useState<FieldRecord>({
    id: "d-1",
    version: 1,
    name: "Fleet renewal 2027",
    stage: "proposal",
    website: "https://brandt.example/",
  });
  const edit: RailEdit = {
    kind: "deal",
    record,
    fields: FIELDS,
    canEdit,
    save: async (values) => {
      setRecord((current) => ({
        ...current,
        ...values,
        version: (current.version ?? 0) + 1,
      }));
    },
  };
  const website = String(record.website ?? "");
  return (
    <StoryProviders>
      <FieldGrid>
        <FieldRow label="Name">
          <RailField
            edit={edit}
            keys={["name"]}
            label="Name"
            reading={String(record.name ?? "")}
            text={String(record.name ?? "")}
          />
        </FieldRow>
        <FieldRow label="Stage">
          <RailField
            edit={edit}
            keys={["stage"]}
            label="Stage"
            reading={
              STAGES.find((stage) => stage.value === record.stage)?.label
            }
          />
        </FieldRow>
        <FieldRow label="Website">
          <RailField
            edit={edit}
            keys={["website"]}
            label="Website"
            link
            reading={<OffsiteLink href={website}>{website}</OffsiteLink>}
          />
        </FieldRow>
      </FieldGrid>
    </StoryProviders>
  );
}

describe("a record's rail field", () => {
  it("offers each value as a Change button and keeps a link a link", async () => {
    render(<Rail />);
    expect(
      await screen.findByRole("button", {
        name: "Change Name Fleet renewal 2027",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /brandt\.example/ }),
    ).toHaveAttribute("href", "https://brandt.example/");
  });

  it("shows a reader who may not edit the values plain, the link still a link", async () => {
    render(<Rail canEdit={false} />);
    expect(
      await screen.findByRole("link", { name: /brandt\.example/ }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("holds a choice's pick until Save", async () => {
    const user = userEvent.setup();
    render(<Rail />);
    await user.click(
      await screen.findByRole("button", { name: /^Change Stage/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Stage" });
    await pickOption(user, within(dialog).getByRole("combobox"), "Won");
    expect(
      screen.getByRole("button", { name: "Change Stage Proposal" }),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(
      await screen.findByRole("button", { name: "Change Stage Won" }),
    ).toBeInTheDocument();
  });

  it("opens the edit form from a link's pill, never the link", async () => {
    const user = userEvent.setup();
    render(<Rail />);
    await user.click(
      await screen.findByRole("button", { name: /^Change Website/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Website" });
    await waitFor(() =>
      expect(
        within(dialog).getByDisplayValue("https://brandt.example/"),
      ).toBeInTheDocument(),
    );
  });
});
