// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { NewContactAction } from "../../components/newcontact";

export function ContactCreateAction({
  startCreating = false,
  refusalId,
}: Readonly<{
  startCreating?: boolean;
  // The list's one sentence saying why a refused create is refused.
  refusalId?: string;
}>) {
  return (
    <NewContactAction
      listCreate={{ open: startCreating }}
      refusalId={refusalId}
      primary
    />
  );
}
