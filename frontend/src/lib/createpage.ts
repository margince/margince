// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The id of a list's create page, `#/deals/new`: the list with its create form
// open. In lib/ so the shell and a screen's own verbs can both name it.
export const CREATE_ID = "new";

// The stage a board column's Add deal opens the form in. Only the create page
// reads it, so the list it closes back to drops it.
export const CREATE_IN_STAGE_PARAM = "new_in_stage";

export const CREATE_PAGE_DIALS: readonly string[] = [CREATE_IN_STAGE_PARAM];
