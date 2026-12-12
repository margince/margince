// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftfloor

import (
	"slices"
	"strings"
)

// vietnameseFamilyNames are the common Vietnamese family names, lower-cased,
// each in its Vietnamese and its plain ASCII spelling. A Vietnamese name puts
// the family name first and the given name last. The screen keeps the same
// list in frontend/src/format/greetingname.ts, held by
// backend/gates/frontendgivenname_test.go.
var vietnameseFamilyNames = setOfNames(
	"nguyễn", "nguyen", "trần", "tran", "lê", "le", "phạm", "pham", "hoàng", "hoang",
	"huỳnh", "huynh", "phan", "vũ", "vu", "võ", "vo", "đặng", "dang", "bùi", "bui",
	"đỗ", "do", "hồ", "ho", "ngô", "ngo", "dương", "duong", "lý", "ly", "đinh", "dinh",
	"trương", "truong", "đào", "dao", "đoàn", "doan", "trịnh", "trinh", "lương", "luong",
	"cao", "chu", "quách", "quach", "tăng", "tang", "triệu", "trieu", "kiều", "kieu",
	"vương", "vuong", "lưu", "luu", "phùng", "phung", "lâm", "lam", "tạ", "ta",
)

// honorifics are titles written before a name, lower-cased with their dot. A
// greeting by name skips them. The screen keeps the same list beside the family
// names, held by the same gate.
var honorifics = setOfNames(
	"dr.", "prof.", "mag.", "ing.", "dipl.-ing.", "mr.", "mrs.", "ms.",
	"ths.", "ts.", "pgs.", "gs.",
)

func setOfNames(names ...string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, name := range names {
		out[name] = true
	}
	return out
}

// VietnameseFamilyNames lists the family names, for the parity gate.
func VietnameseFamilyNames() []string { return namesOf(vietnameseFamilyNames) }

// Honorifics lists the titles a greeting skips, for the parity gate.
func Honorifics() []string { return namesOf(honorifics) }

func namesOf(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	return out
}

// GivenName is the word of a display name a greeting uses. That is the last
// word when the name starts with a Vietnamese family name, else the first.
// A name that also ends with one is written in Western order already, and a
// title before the name is no part of it.
func GivenName(display string) string {
	fields := slices.DeleteFunc(strings.Fields(OneLine(display)), func(word string) bool {
		return honorifics[strings.ToLower(word)]
	})
	switch {
	case len(fields) == 0:
		return ""
	case len(fields) > 1 && familyName(fields[0]) && !familyName(fields[len(fields)-1]):
		return fields[len(fields)-1]
	default:
		return fields[0]
	}
}

func familyName(word string) bool { return vietnameseFamilyNames[strings.ToLower(word)] }
