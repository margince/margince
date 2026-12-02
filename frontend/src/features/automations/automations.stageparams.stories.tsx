// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { StageParamSelect } from "./automations.stageparams";

// The pipeline and stage pickers of an automation's parameters. Both read the
// pipelines; when that read fails the picker is replaced by a refusal with a retry.
const stages = ["Qualify", "Proposal", "Signed"].map((name, index) => ({
  id: `s${index + 1}`,
  pipeline_id: "pl",
  name,
  position: index + 1,
  semantic: "open",
  win_probability: 10 + index * 30,
}));

function routePipelines(failing: boolean) {
  installFetchStub({
    "GET /pipelines": () =>
      failing
        ? jsonResponse(
            {
              title: "Service Unavailable",
              status: 503,
              detail: "The pipelines could not be read just now.",
            },
            503,
          )
        : jsonResponse({
            data: [
              {
                id: "pl",
                name: "Sales",
                is_default: true,
                position: 0,
                stages,
              },
            ],
            page: { next_cursor: null },
          }),
  });
}

function Picker({
  kind,
  value = "",
  failing = false,
}: Readonly<{
  kind: "pipeline" | "stages";
  value?: string;
  failing?: boolean;
}>) {
  routePipelines(failing);
  return (
    <StoryProviders>
      <StageParamSelect
        kind={kind}
        pipelineId="pl"
        value={value}
        onChange={() => undefined}
        control={{ id: "stage-param" }}
      />
    </StoryProviders>
  );
}

const meta: Meta = {
  title: "Settings/Data/Automations/Stage parameters",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const PipelinePicker: Story = {
  render: () => <Picker kind="pipeline" value="pl" />,
};

export const StagePicker: Story = {
  render: () => <Picker kind="stages" value='["s1","s2"]' />,
};

export const PipelinesNotLoaded: Story = {
  render: () => <Picker kind="stages" failing />,
};
