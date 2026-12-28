// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webread

import (
	"errors"
	"net/url"
)

const (
	// maxURLBytes bounds one address this package reads or reports. A relative
	// reference is stored with its page's whole address in front of it.
	maxURLBytes = 8 << 10
	// maxHarvestBytes bounds the addresses one harvest takes from one page. A
	// crawl keeps those of every page, beside the page bytes it counts.
	maxHarvestBytes = 256 << 10
)

// ErrURLTooLong marks an address longer than any page needs, asked for or
// redirected to.
var ErrURLTooLong = errors.New("webread: the URL is too long to read")

func checkURLLength(target *url.URL) error {
	if len(target.String()) > maxURLBytes {
		return ErrURLTooLong
	}
	return nil
}

// urlHarvest is the distinct addresses one harvest took, within its bounds.
type urlHarvest struct {
	seen  map[string]bool
	bytes int
}

// admit reports whether address is new and still fits. A harvest that is full
// keeps what it has: the addresses first on a page are its navigation.
func (h *urlHarvest) admit(address string) bool {
	if len(address) > maxURLBytes || h.bytes+len(address) > maxHarvestBytes || h.seen[address] {
		return false
	}
	if h.seen == nil {
		h.seen = map[string]bool{}
	}
	h.seen[address] = true
	h.bytes += len(address)
	return true
}
