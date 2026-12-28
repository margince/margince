// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package interval supplies the same binomial interval to certification and offline mail replay.
package interval

import "math"

// Wilson retains the compile-time square of the quantile to avoid changing boundary grades.
func Wilson(passed, runs int, confidenceZ, z2 float64) (lower, upper float64) {
	if runs == 0 {
		return 0, 1
	}
	n := float64(runs)
	p := float64(passed) / n
	centre := p + z2/(2*n)
	radius := confidenceZ * math.Sqrt(p*(1-p)/n+z2/(4*n*n))
	denom := 1 + z2/n
	return (centre - radius) / denom, (centre + radius) / denom
}
