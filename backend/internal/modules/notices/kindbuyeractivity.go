// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

// KindBuyerActivity tells a deal's owner that new buyer activity moved the deal
// to Act now or Review. It rides the system class, which a seat can switch off.
const KindBuyerActivity = "buyer_activity"

func init() { classByKind[KindBuyerActivity] = classSystem }
