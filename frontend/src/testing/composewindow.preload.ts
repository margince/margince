// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The composer, then its window, load on first use. Tests run shuffled, so any case that opens the
// composer can be the first and wait out that cold load. A file that imports this loads both while
// it is collected instead.
await (await import("../features/mail/compose")).loadComposeWindow();

export {};
