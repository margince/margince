// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

// Special names the role a folder plays in the mailbox, as the file itself
// records it. Display names change with the language of the Outlook that wrote
// the file, so a role is never read from a name.
const (
	SpecialSent    = "sent"
	SpecialDeleted = "deleted"
	SpecialJunk    = "junk"
)

// Entry-id properties that point at a special folder. Junk Email is the fifth
// value of the additional-folders list, per the MS-OXOSFLD layout.
const (
	propWastebasketEntry = 0x35E3
	propSentMailEntry    = 0x35E4
	propAdditionalRen    = 0x36D8
	renJunkIndex         = 4
	maxRenBytes          = 4 << 10
)

// entryNID reads the node id out of a 24-byte folder entry id.
func entryNID(b []byte) (uint32, bool) {
	if len(b) != 24 {
		return 0, false
	}
	return le32(b[20:]), true
}

// multiBinaryAt returns value i of a multi-valued binary property. The value
// starts with a count and one offset per entry, so a bad offset is ignored.
func multiBinaryAt(b []byte, i int) []byte {
	if len(b) < 4 {
		return nil
	}
	count := int(le32(b))
	if i >= count || len(b) < 4+4*count {
		return nil
	}
	start := int(le32(b[4+4*i:]))
	end := len(b)
	if i+1 < count {
		end = int(le32(b[8+4*i:]))
	}
	if start < 4+4*count || start > end || end > len(b) {
		return nil
	}
	return b[start:end]
}

// noteSpecials records which folders a property context names as sent,
// deleted or junk. The first claim for a role wins, so the message store
// outranks a folder.
func (r *Reader) noteSpecials(p *pc) {
	claim := func(role string, entry []byte) {
		nid, ok := entryNID(entry)
		if !ok {
			return
		}
		if _, taken := r.roleNID[role]; !taken {
			r.roleNID[role] = nid
		}
	}
	if b, ok := p.bytes(propWastebasketEntry, 64); ok {
		claim(SpecialDeleted, b)
	}
	if b, ok := p.bytes(propSentMailEntry, 64); ok {
		claim(SpecialSent, b)
	}
	if b, ok := p.bytes(propAdditionalRen, maxRenBytes); ok {
		claim(SpecialJunk, multiBinaryAt(b, renJunkIndex))
	}
}

// special is the role of folder id, or "". A folder that two roles
// claim has none, so every reader of the same file answers the same way.
func (r *Reader) special(id uint32) string {
	found := ""
	for _, role := range []string{SpecialSent, SpecialDeleted, SpecialJunk} {
		if nid, ok := r.roleNID[role]; !ok || nid != id {
			continue
		}
		if found != "" {
			return ""
		}
		found = role
	}
	return found
}
