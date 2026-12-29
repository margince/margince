// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"fmt"
	"sort"
	"strings"
)

// Node ids fixed by the format.
const (
	nidMessageStore = 0x21
	nidRootFolder   = 0x122

	propDisplayName    = 0x3001
	propContainerClass = 0x3613
	propIPMSubtree     = 0x35E0
	propPassword       = 0x67FF
)

// Folder is one mail folder. Path is slash-separated and relative to the
// mailbox's top folder, for example "Inbox/Customers".
type Folder struct {
	ID       uint64
	Path     string
	Messages int
	// Special is the folder's role from the file's own record: SpecialSent,
	// SpecialDeleted, SpecialJunk or "".
	Special string
}

type folderInfo struct {
	id       uint32
	path     string
	messages int
	special  string
}

// tableNID derives a folder's table nid. The format reuses the folder's index
// with another type in the low five bits.
func tableNID(folder, kind uint32) uint32 { return folder&^0x1F | kind }

const (
	kindHierarchy = 0x0D
	kindContents  = 0x0E
)

const (
	// maxFolderText bounds a folder's name and class. Outlook takes 255 characters.
	maxFolderText = 1 << 10
	// maxPathBytes bounds the folder paths held together. Every folder keeps
	// the names above it, so a deep tree would hold a long name many times.
	maxPathBytes = 8 << 20
)

// checkStore refuses password-protected files and finds the top of the mail
// folder tree. The format keeps only a CRC of the password. An owner who
// protected the file did not mean it to be read elsewhere.
func (r *Reader) checkStore() error {
	n, err := r.nodeByNID(nidMessageStore)
	if err != nil {
		return err
	}
	if n == nil {
		return damaged("message store", "node is missing")
	}
	p, err := r.openPC(n)
	if err != nil {
		return err
	}
	if v, ok := p.u32(propPassword); ok && v != 0 {
		return fmt.Errorf("%w: the file has a password, remove it in Outlook first", ErrEncrypted)
	}
	r.noteSpecials(p)
	if b, ok := p.bytes(propIPMSubtree, 64); ok && len(b) >= 24 {
		r.subtree = le32(b[20:])
	}
	return p.err
}

// mailClass reports whether a container class holds mail. An empty class
// counts as mail because Outlook leaves it empty on Inbox and Sent Items.
func mailClass(class string) bool {
	class = strings.ToLower(class)
	return class == "" || strings.HasPrefix(class, "ipf.note")
}

func (r *Reader) loadFolders() error {
	if r.loaded {
		return nil
	}
	root := r.subtree
	if root == 0 {
		root = nidRootFolder
	}
	seen := map[uint32]bool{root: true}
	total, pathBytes := 0, 0
	if err := r.noteTopSpecials(root); err != nil {
		return err
	}
	var walk func(parent uint32, prefix string, depth int) error
	walk = func(parent uint32, prefix string, depth int) error {
		kids, err := r.childFolders(parent)
		if err != nil {
			return err
		}
		for _, id := range kids {
			if seen[id] {
				return damaged("folders", fmt.Sprintf("folder %#x appears twice in the tree", id))
			}
			seen[id] = true
			// Every folder opened counts, mail or not, since opening is the cost.
			if len(seen) > r.lim.MaxFolders+1 {
				return fmt.Errorf("%w: more than %d folders", ErrTooLarge, r.lim.MaxFolders)
			}
			if err := r.overread(); err != nil {
				return err
			}
			name, class, p, err := r.folderIdentity(id)
			if err != nil {
				return err
			}
			r.noteSpecials(p)
			if !mailClass(class) {
				continue
			}
			if depth > r.lim.MaxDepth {
				return fmt.Errorf("%w: more than %d levels", ErrTooLarge, r.lim.MaxDepth)
			}
			count, err := r.messageCount(id)
			if err != nil {
				return err
			}
			if total += count; total > r.lim.MaxMessages {
				return fmt.Errorf("%w: more than %d messages", ErrTooLarge, r.lim.MaxMessages)
			}
			if pathBytes += len(prefix) + len(name); pathBytes > maxPathBytes {
				return fmt.Errorf("%w: folder paths are over %d bytes together", ErrTooLarge, maxPathBytes)
			}
			path := prefix + name
			r.folders = append(r.folders, folderInfo{id: id, path: path, messages: count})
			if err := walk(id, path+"/", depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, "", 1); err != nil {
		r.folders = nil
		return err
	}
	for i := range r.folders {
		r.folders[i].special = r.special(r.folders[i].id)
	}
	r.loaded = true
	return nil
}

// noteTopSpecials reads the roles recorded on the mailbox's top folders, which
// the walk below does not open.
func (r *Reader) noteTopSpecials(subtree uint32) error {
	for _, id := range []uint32{subtree, nidRootFolder} {
		n, err := r.nodeByNID(id)
		if err != nil || n == nil {
			if err != nil {
				return err
			}
			continue
		}
		p, err := r.openPC(n)
		if err != nil {
			return err
		}
		r.noteSpecials(p)
		if p.err != nil {
			return p.err
		}
	}
	return nil
}

func (r *Reader) childFolders(parent uint32) ([]uint32, error) {
	n, err := r.nodeByNID(tableNID(parent, kindHierarchy))
	if err != nil || n == nil {
		return nil, err
	}
	t, err := r.openTC(n)
	if err != nil {
		return nil, err
	}
	ids := make([]uint32, 0, t.count())
	for _, ref := range t.rows {
		ids = append(ids, ref.id)
	}
	return ids, nil
}

// folderIdentity reads a folder's own property context rather than the
// parent's hierarchy row, because the row's columns are optional.
func (r *Reader) folderIdentity(id uint32) (name, class string, p *pc, err error) {
	n, err := r.nodeByNID(id)
	if err != nil {
		return "", "", nil, err
	}
	if n == nil {
		return "", "", nil, damaged("folders", fmt.Sprintf("folder %#x is listed but missing", id))
	}
	p, err = r.openPC(n)
	if err != nil {
		return "", "", nil, err
	}
	name = strings.ReplaceAll(strings.TrimSpace(p.text(propDisplayName, 0, maxFolderText)), "/", "_")
	if name == "" {
		name = "(unnamed)"
	}
	return name, p.text(propContainerClass, 0, maxFolderText), p, p.err
}

// contentsTable keeps the last table it opened, so the pages of one folder
// reuse its sorted row index instead of rebuilding it. Only one table is held,
// which bounds the memory, and a reader is never used by two callers at once.
func (r *Reader) contentsTable(id uint32) (*tc, error) {
	if r.active != nil && r.activeID == id {
		return r.active, nil
	}
	n, err := r.nodeByNID(tableNID(id, kindContents))
	if err != nil || n == nil {
		return nil, err
	}
	t, err := r.openTC(n)
	if err == nil {
		r.active, r.activeID = t, id
	}
	return t, err
}

func (r *Reader) messageCount(id uint32) (int, error) {
	t, err := r.contentsTable(id)
	if err != nil || t == nil {
		return 0, err
	}
	return t.count(), nil
}

// Folders returns the mail folders in tree order: IPF.Note folders and the
// folders below them that are not of another class.
func (r *Reader) Folders() ([]Folder, error) {
	if err := r.loadFolders(); err != nil {
		return nil, err
	}
	out := make([]Folder, len(r.folders))
	for i, f := range r.folders {
		out[i] = Folder{ID: uint64(f.id), Path: f.path, Messages: f.messages, Special: f.special}
	}
	return out, nil
}

// targets resolves the folder ids of a walk, in ascending id order.
func (r *Reader) targets(ids []uint64) ([]folderInfo, error) {
	all := append([]folderInfo(nil), r.folders...)
	if ids != nil {
		byID := map[uint64]folderInfo{}
		for _, f := range all {
			byID[uint64(f.id)] = f
		}
		all = all[:0]
		for _, id := range ids {
			f, ok := byID[id]
			if !ok {
				return nil, fmt.Errorf("pstfile: folder %d is not a mail folder of this file", id)
			}
			all = append(all, f)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].id < all[j].id })
	out := all[:0]
	for _, f := range all {
		if len(out) == 0 || f.id != out[len(out)-1].id {
			out = append(out, f)
		}
	}
	return out, nil
}
