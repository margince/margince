// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
)

// Ladder returns the tiers to try for a task. An explicit order takes precedence over model-specific defaults.
func (cfg RoutingConfig) Ladder(task Task) []Tier {
	if order, reordered := cfg.TaskLadders[task]; reordered {
		return slices.Clone(order)
	}
	if task == TaskHomeReview {
		// Tier names alone do not guarantee equivalent review quality.
		frontier, premium := cfg.Tiers[TierFrontier], cfg.Tiers[TierPremium]
		if sameHost(providerGemini, cfg.Providers[providerGemini].BaseURL, "") &&
			frontier.Provider == providerGemini && path.Base(frontier.Model) == geminiHydrogen && sameHost(providerGemini, frontier.BaseURL, "") &&
			premium.Provider == providerGemini && path.Base(premium.Model) == gemini38Flash && sameHost(providerGemini, premium.BaseURL, "") {
			return []Tier{TierPremium}
		}
		return []Tier{TierFrontier}
	}
	return TaskLadder(task)
}

func (cfg RoutingConfig) validateTaskLadders() error {
	for _, task := range slices.Sorted(maps.Keys(cfg.TaskLadders)) {
		contract, known := taskLadders[task]
		if !known {
			return fmt.Errorf("ai: routing config: task_ladders names %q, which is no task", task)
		}
		order := cfg.TaskLadders[task]
		if len(order) == 0 {
			return fmt.Errorf("ai: routing config: task_ladders.%s needs at least one rung from %v", task, contract)
		}
		for i, tier := range order {
			if !slices.Contains(contract, tier) || slices.Contains(order[:i], tier) {
				return fmt.Errorf("ai: routing config: task_ladders.%s is %v; use distinct rungs from %v", task, order, contract)
			}
		}
	}
	return nil
}

// retiredTasks are tasks a release removed. A binding written before then, in
// the store or the environment, may still order one, and refusing it would
// leave the installation with no models. Any other unknown name is refused.
var retiredTasks = []Task{"extension_task"}

// RetiredTasks lists them for the activity contract, whose filter keeps a
// retired name while rows written under it are still served.
func RetiredTasks() []Task { return slices.Clone(retiredTasks) }

// Retired tasks and the former single-rung extraction default must not
// invalidate an otherwise usable binding on upgrade.
func (cfg RoutingConfig) withoutRetiredTaskLadders() RoutingConfig {
	kept := maps.Clone(cfg.TaskLadders)
	maps.DeleteFunc(kept, func(task Task, order []Tier) bool {
		return slices.Contains(retiredTasks, task) ||
			(task == TaskSignalExtract && slices.Equal(order, []Tier{TierFrontier}))
	})
	if len(kept) < len(cfg.TaskLadders) {
		cfg.TaskLadders = kept
	}
	return cfg
}

// WithStockTaskLadders refreshes a preset only when the saved binding still
// matches its stock models and has no ladder or the former stock Gemini order.
func (cfg RoutingConfig) WithStockTaskLadders() (RoutingConfig, bool) {
	refreshingGemini := len(cfg.TaskLadders) > 0
	if refreshingGemini && !formerGeminiLadders(cfg.TaskLadders) {
		return cfg, false
	}
	var adopt map[Task][]Tier
	matched := false
	for _, name := range slices.Sorted(maps.Keys(stockPresets)) {
		if refreshingGemini && name != "gemini_cloud.yaml" && name != "gemini_vertex_eu.yaml" {
			continue
		}
		stock, err := ParsePreset([]byte(stockPresets[name]))
		if err != nil || !sameTierModels(cfg.Tiers, stock.Tiers) {
			continue
		}
		// Two committed presets that bind these tiers and order tasks
		// differently, one of them not at all, leave the install's choice unknown.
		if matched && !reflect.DeepEqual(adopt, stock.TaskLadders) {
			return cfg, false
		}
		adopt, matched = stock.TaskLadders, true
	}
	if len(adopt) == 0 {
		return cfg, false
	}
	cfg.TaskLadders = maps.Clone(adopt)
	return cfg, true
}

func formerGeminiLadders(ladders map[Task][]Tier) bool {
	tasks := []Task{TaskAgentLoop, TaskNlSearch, TaskVoiceBuild, TaskRewrite, TaskGrowthFit, TaskDraftReply, TaskSummarize}
	return len(ladders) == len(tasks) && !slices.ContainsFunc(tasks, func(task Task) bool {
		return !slices.Equal(ladders[task], []Tier{TierPremium, TierCheapCloud})
	})
}

func sameTierModels(a, b map[Tier]ProviderConfig) bool {
	return maps.EqualFunc(a, b, func(x, y ProviderConfig) bool {
		return x.Provider == y.Provider && x.Model == y.Model && x.ThinkingLevel == y.ThinkingLevel
	})
}
