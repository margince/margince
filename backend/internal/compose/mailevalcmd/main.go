// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command mailevalcmd scores frozen, de-identified email assessments offline.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/maileval"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 || (args[0] != "compare" && args[0] != "campaign" && len(args) != 1) {
		return errors.New("choose screen, rank, route, grade, forecast, seal, compare or campaign and pipe JSON to stdin")
	}
	decoder := json.NewDecoder(in)
	decoder.DisallowUnknownFields()
	switch args[0] {
	case "screen":
		return process(decoder, out, maileval.ReplayScreens)
	case "rank":
		return process(decoder, out, maileval.RankOwnerMail)
	case "route":
		return process(decoder, out, maileval.ReplayOwnerRoutes)
	case "grade":
		return process(decoder, out, compose.GradeRecordedMail)
	case "forecast":
		rows, err := maileval.Forecasts()
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(rows)
	case "seal":
		return process(decoder, out, maileval.Freeze)
	case "compare":
		return process(decoder, out, func(p maileval.Panel) (maileval.Comparison, error) {
			if err := checkSeals(args[1:], p); err != nil {
				return maileval.Comparison{}, err
			}
			return maileval.Compare(p, 98)
		})
	case "campaign":
		return process(decoder, out, func(c maileval.Campaign) (maileval.Report, error) {
			if err := checkSeals(args[1:], c.Development, c.Historical, c.Unseen); err != nil {
				return maileval.Report{}, err
			}
			return c.Evaluate()
		})
	default:
		return errors.New("unknown mail evaluation mode")
	}
}

func process[
	Input maileval.RouteSample | []maileval.OwnerEvidence | []maileval.ScreenEvidence |
		compose.RecordedMailCase | maileval.Sample | maileval.Panel | maileval.Campaign,
	Output maileval.RouteReport | []maileval.Ranking | []maileval.Screen |
		compose.MailGrade | maileval.Seal | maileval.Comparison | maileval.Report,
](d *json.Decoder, w io.Writer, fn func(Input) (Output, error)) error {
	var input Input
	if err := d.Decode(&input); err != nil {
		return errors.New("expected one mail evaluation input matching the selected mode")
	}
	if err := d.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("remove trailing input after the evaluation")
	}
	result, err := fn(input)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(w).Encode(result); err != nil {
		return fmt.Errorf("write mail evaluation: %w", err)
	}
	return nil
}

func checkSeals(paths []string, panels ...maileval.Panel) error {
	if len(paths) != len(panels) {
		return errors.New("provide one independently archived seal file per panel")
	}
	for _, panel := range panels {
		path := paths[0]
		paths = paths[1:]
		raw, err := os.ReadFile(path) // #nosec G304 G703 -- the evaluator operator names the trusted archive on the command line
		if err != nil {
			return errors.New("cannot read archived seal")
		}
		var archived maileval.Seal
		if json.Unmarshal(raw, &archived) != nil || archived != panel.Seal {
			return errors.New("panel does not match archived seal")
		}
	}
	return nil
}
