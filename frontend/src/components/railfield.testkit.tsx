// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { FieldGrid, FieldRow } from "../design-system/fieldgrid";
import { OffsiteLink } from "../design-system/offsitelink";
import { StoryProviders } from "../testing/story-utils";
import type { CreateField } from "./create";
import { type RailEdit, RailField } from "./railfield";
import type { FieldRecord } from "./recordfieldtypes";

// A deal's left column with a plain field, a choice and a link, shared by the
// story and the test so both draw the one rail.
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

export function Rail({ canEdit = true }: Readonly<{ canEdit?: boolean }>) {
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
      <div style={{ maxWidth: 340 }}>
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
      </div>
    </StoryProviders>
  );
}
