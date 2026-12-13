// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package database

import "testing"

func TestTheAPIPoolRefusesASizeThatCannotHoldALeaseBesideItsTransaction(t *testing.T) {
	for dsn, accepted := range map[string]bool{
		"postgres://localhost/test?pool_max_conns=1": false,
		"postgres://localhost/test?pool_max_conns=2": true,
		"postgres://localhost/test":                  true,
	} {
		cfg, err := PoolConfig(dsn)
		if err != nil {
			t.Fatalf("%s: %v", dsn, err)
		}
		if err := CheckAPIPoolSize(cfg); (err == nil) != accepted {
			t.Fatalf("%s: CheckAPIPoolSize = %v, want accepted=%v", dsn, err, accepted)
		}
	}
}

func TestAPoolKeepsOneConnectionOutsideItsLeases(t *testing.T) {
	for connections, want := range map[int32]int{1: 1, 2: 1, 3: 2, 10: 9} {
		if got := LeaseSlots(connections); got != want {
			t.Errorf("LeaseSlots(%d) = %d, want %d", connections, got, want)
		}
	}
}
