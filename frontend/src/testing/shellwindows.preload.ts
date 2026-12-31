// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The shell's windows load on first use. A test file that
// imports this loads them while it is collected, so no case waits for them.
import "../features/automations/approvaldrawer";
import "../features/mail/composewindow";
import "../features/mail/openemaildrawer";
import "../features/worklist/taskdetailmodal";
