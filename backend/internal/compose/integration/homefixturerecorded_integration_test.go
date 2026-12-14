// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The German and the mixed Home fixture store the model's owed verdicts for
// their mails without a model call, so the merge gate needs no paid lane. This
// test ties those stored answers to the certification corpus: the corpus cases
// in aicert/corpus/owed_verdict hold the same mail and the same verdict, and a
// paid certification run scores a model against them. A fixture answer that
// drifts from its corpus case fails here.

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestHomeFixtureStoresTheCertifiedAnswersForItsMails(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"en":    "../aicert/corpus/owed_verdict/home_fixture_mails_en.yaml",
		"de":    "../aicert/corpus/owed_verdict/home_fixture_mails_de.yaml",
		"mixed": "../aicert/corpus/owed_verdict/home_fixture_mails_mixed_en_de.yaml",
	}
	modes := []smallMode{smallMail, smallNextWeek, smallReadiness}
	for lang, path := range cases {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Fixture []struct {
					Body string `yaml:"body"`
				} `yaml:"fixture"`
				Expect struct {
					Answer []string `yaml:"answer"`
				} `yaml:"expect"`
			}
			if err := yaml.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			if len(doc.Fixture) != len(doc.Expect.Answer) {
				t.Fatalf("%d mails and %d answers in %s", len(doc.Fixture), len(doc.Expect.Answer), path)
			}
			certified := map[string]string{}
			for i, mail := range doc.Fixture {
				certified[mail.Body] = doc.Expect.Answer[i]
			}
			stored := map[string]string{}
			for _, mode := range modes {
				for _, answer := range buildHomeFixture(t, lang, mode).answers {
					stored[answer.body] = answer.verdict
				}
			}
			for body, verdict := range stored {
				want, ok := certified[body]
				if !ok {
					t.Errorf("%s: the fixture stores %q for %q, which no corpus case holds", lang, verdict, body)
					continue
				}
				if want != verdict {
					t.Errorf("%s: the fixture stores %q for %q, the corpus case certifies %q", lang, verdict, body, want)
				}
			}
			if len(stored) != len(certified) {
				t.Errorf("%s: the fixture stores %d answers, the corpus case holds %d", lang, len(stored), len(certified))
			}
			if len(stored) == 0 {
				t.Errorf("%s: the fixture stored no answers", lang)
			}
		})
	}
}
