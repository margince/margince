import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import {
  ZaloDomainFileDialog,
  ZaloDomainFileStep,
  ZaloDomainFileStop,
} from "./connectors.zalodomain";

type ZaloDomainFile = components["schemas"]["ZaloDomainVerification"];

const PATH = "/channel-connections/zalo-oa/domain-verification";
const CODE = "VzQC6wkaBK1jshzBv_ibOnRbZKpwcbmMDpG";
const SERVED: ZaloDomainFile = {
  fileName: `zalo_verifier${CODE}.html`,
  fileUrl: `https://crm.example/zalo_verifier${CODE}.html`,
  locks: [],
};

/** The domain step as the Zalo setup shows it, over the file the api serves. */
function DomainStep({ file }: Readonly<{ file: ZaloDomainFile }>) {
  installFetchStub({
    [`GET ${PATH}`]: () => jsonResponse(file),
    [`PUT ${PATH}`]: () => jsonResponse(SERVED),
  });
  return (
    <StoryProviders>
      <Checklist>
        <ChecklistStep
          state="open"
          title={en["addChannel.zalo.consoleDomain"]}
          caption={en["addChannel.zalo.consoleDomainHelp"]}
        >
          <ZaloDomainFileStep />
        </ChecklistStep>
      </Checklist>
    </StoryProviders>
  );
}

const meta: Meta<typeof DomainStep> = {
  title: "Settings/Data/Integrations/Zalo domain file",
  component: DomainStep,
};
export default meta;
type Story = StoryObj<typeof DomainStep>;

export const NoFileYet: Story = { args: { file: { locks: [] } } };

export const Served: Story = { args: { file: SERVED } };

export const SetByServerConfiguration: Story = {
  args: {
    file: {
      ...SERVED,
      locks: [
        {
          key: "capture.zalo_domain_verifier",
          origin: {
            source: "env",
            name: "MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER",
          },
        },
      ],
    },
  },
};

export const Dialog: StoryObj<typeof ZaloDomainFileDialog> = {
  render: () => {
    installFetchStub({});
    return (
      <StoryProviders>
        <ZaloDomainFileDialog current="" onClose={() => undefined} />
      </StoryProviders>
    );
  },
};

export const ChangeDialog: StoryObj<typeof ZaloDomainFileDialog> = {
  render: () => {
    installFetchStub({});
    return (
      <StoryProviders>
        <ZaloDomainFileDialog
          current={SERVED.fileName ?? ""}
          onClose={() => undefined}
        />
      </StoryProviders>
    );
  },
};

export const StopServing: StoryObj<typeof ZaloDomainFileStop> = {
  render: () => {
    installFetchStub({});
    return (
      <StoryProviders>
        <ZaloDomainFileStop
          fileName={SERVED.fileName ?? ""}
          onClose={() => undefined}
        />
      </StoryProviders>
    );
  },
};
