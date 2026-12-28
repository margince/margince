// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package optional converts between a string and a pointer whose nil means no text.
//
// Held by: TestAMappingHelperIsWrittenOnce (backend/gates/onemappinghelper_test.go)
package optional

// OrEmpty answers the string s points at, and "" for nil.
func OrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// NonEmpty answers a pointer to s, and nil for "". An empty string stored in a
// column would satisfy every IS NOT NULL a reader writes.
func NonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
