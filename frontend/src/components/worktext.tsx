// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { GeneratedText } from "../design-system/generatedtext";
import { VoiceWords } from "../design-system/voiceend";
import { displayedTitle } from "../lib/systemdisplay";

/**
 * A row's words, with the title of a task in the reader's language where a
 * model wrote it. What follows the title is the app's own and stays as it is.
 */
export function WorkText({
  item,
  text,
}: Readonly<{ item: components["schemas"]["WorklistItem"]; text: string }>) {
  const title = displayedTitle(item);
  if (item.source !== "task" || !title || !text.startsWith(title))
    return <VoiceWords>{text}</VoiceWords>;
  return (
    <>
      <GeneratedText activityId={item.id} display={item.system_display} inline>
        {title}
      </GeneratedText>
      <VoiceWords>{text.slice(title.length)}</VoiceWords>
    </>
  );
}
