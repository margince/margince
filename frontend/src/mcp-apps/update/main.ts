// The update card: what an update_record call changed, field by field, or why it
// changed nothing. Every update reaches this card. It calls no tool, so it
// declares no actions.

import { el } from "../bridge";
import { viewRenderer } from "../parts";
import {
  changesOf,
  changeTable,
  nounPhrase,
  recordLine,
  recordName,
  recordNoun,
  refusalPanel,
  savedPanel,
} from "../summary";
import { asRecord, asText, type ToolCall, type Warning } from "../types";
import { say } from "../words";
import "../view.css";

/** render draws the card, keeping the reader's place across a redraw. */
export const render = viewRenderer(draw);

function draw(
  root: HTMLElement,
  data: unknown,
  _warnings: Warning[],
  call: ToolCall,
): void {
  root.replaceChildren();
  root.appendChild(
    call.refusal === null
      ? updatedPanel(asRecord(data))
      : refusalPanel(say("mcpApps.nothingChanged"), call.refusal),
  );
}

/** updatedPanel says what an update changed. */
function updatedPanel(updated: Record<string, unknown>): HTMLElement {
  const fields = asRecord(updated.fields);
  const noun = recordNoun(asText(updated.record_type), fields);
  const name = recordName(fields);
  const rows = changeTable(changesOf(updated.changes), { before: true });
  const said = rows ?? el("p", "intro", say("mcpApps.saved"));
  const title = say("mcpApps.updated", { noun: nounPhrase(noun) });
  if (name === "") return savedPanel(title, said);
  return savedPanel(title, recordLine(name, asText(updated.id), noun), said);
}
