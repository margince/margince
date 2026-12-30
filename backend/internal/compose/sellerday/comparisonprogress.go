// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// An interrupted run can explain past scores, never authorize new calls.
// Omit all record text, reviewer notes and direct record IDs. Case IDs link to call logs.
type comparisonProgress struct {
	Window       ids.UUID
	LastObserved ComparisonSummary
	Scores       map[ids.UUID][][2]Judgment
}

func (c *Comparison) storageError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.storageErr
}

func (c *Comparison) saveProgress() {
	// Serialize snapshots without holding the scheduler lock during disk I/O.
	c.writing.Lock()
	defer c.writing.Unlock()
	c.mu.Lock()
	if c.storageErr != nil {
		c.mu.Unlock()
		return
	}
	progress := comparisonProgress{Window: c.plan.ID, LastObserved: c.summaryLocked(), Scores: make(map[ids.UUID][][2]Judgment)}
	progress.LastObserved.MeetsReaderTarget = false
	for id, item := range c.cases {
		progress.Scores[id] = item.scores
	}
	c.mu.Unlock()
	if err := c.plan.persist(&progress); err != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.storageErr = err
		c.stopped = true
		c.cancel()
	}
}

// The exclusive claim consumes the entire allowance even after a crash.
func (p ComparisonPlan) claim() error {
	return p.persist(nil)
}

func (p ComparisonPlan) persist(progress *comparisonProgress) error {
	if progress == nil {
		body, err := json.Marshal(p)
		if err != nil {
			return err
		}
		return p.save(p.ID.String()+".json", "", body)
	}
	body, err := json.Marshal(progress)
	if err != nil {
		return err
	}
	return p.save(p.ID.String()+".pending", p.ID.String()+".progress.json", body)
}

// save refuses a name that exists, so only a rename to final may replace a file.
func (p ComparisonPlan) save(name, final string, body []byte) (err error) {
	root, err := os.OpenRoot(p.Directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return errors.New("comparison requires a private directory")
	}
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(append(body, '\n'))
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	if final != "" {
		if err = root.Rename(name, final); err != nil {
			return err
		}
	}
	return dir.Sync()
}
