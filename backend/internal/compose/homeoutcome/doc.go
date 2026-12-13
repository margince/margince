// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package homeoutcome is the write behind Home's outcome list. One press logs
// one call, moves the row's task and changes the deal or lead in one
// transaction, and answers the changed row. It writes through the stores of the
// modules and holds no table of its own. Compose wires the stores and the row reader in.
package homeoutcome
