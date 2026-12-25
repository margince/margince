import { useId, useState } from "react";
import { Radio } from "../../design-system/atoms";
import { ChevronDown, SquareKanban } from "../../design-system/icons";
import { MenuHead } from "../../design-system/listmenu";
import { PopoverSheet } from "../../design-system/popover";
import { useT } from "../../i18n";
import type { Pipeline } from "./deals";

// The toolbar's lead: a button naming the board's pipeline, whose panel
// picks another.
export function PipelinePicker({
  pipelines,
  pipelineId,
  onPick,
}: Readonly<{
  pipelines: Pipeline[];
  pipelineId: string;
  onPick: (id: string) => void;
}>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const name = pipelines.find((each) => each.id === pipelineId)?.name ?? "";
  return (
    <span className="lt-menu-wrap">
      <PopoverSheet
        label={
          <>
            <SquareKanban strokeWidth={1.5} aria-hidden="true" />
            <span className="sr-only">{t("deals.pipeline")}: </span>
            <span className="lt-vface">{name}</span>
            <ChevronDown className="lt-caret" aria-hidden="true" />
          </>
        }
        title={t("deals.pipeline")}
        variant="ghost"
        className="lt-vtrigger"
        panelClassName="lt-vpopover"
        open={open}
        onOpenChange={setOpen}
      >
        <div className="lt-vpanel">
          <fieldset className="lt-vstep" aria-label={t("deals.pipeline")}>
            <MenuHead head={t("deals.pipeline")} />
            <PipelineStep
              pipelines={pipelines}
              pipelineId={pipelineId}
              onPick={(id) => {
                onPick(id);
                setOpen(false);
              }}
            />
          </fieldset>
        </div>
      </PopoverSheet>
    </span>
  );
}

function PipelineStep({
  pipelines,
  pipelineId,
  onPick,
}: Readonly<{
  pipelines: Pipeline[];
  pipelineId: string;
  onPick: (id: string) => void;
}>) {
  const group = useId();
  return (
    <div className="lt-vchoices">
      {pipelines.map((pipeline) => (
        <Radio
          key={pipeline.id}
          className="lt-mi"
          name={group}
          checked={pipeline.id === pipelineId}
          onChange={() => onPick(pipeline.id)}
          label={pipeline.name}
        />
      ))}
    </div>
  );
}
