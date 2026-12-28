// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The task window and the email drawer load on first use. A test file that
// imports this loads them while it is collected, so no case waits for them.
import "../features/mail/openemaildrawer";
import "../features/worklist/taskdetailmodal";
