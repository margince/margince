// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command api-notice announces deprecated API operations in the release notes
// and records the release that announced them in the contract.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/margince/margince/backend/tools/internal/apideprecation"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("api-notice: ")
	if len(os.Args) < 2 {
		log.Fatal("pass list or record")
	}
	var err error
	switch command, args := os.Args[1], os.Args[2:]; command {
	case "list":
		err = list(args, os.Stdout, os.Stderr)
	case "record":
		err = record(args, os.Stdout, os.Stderr, time.Now().UTC())
	default:
		err = fmt.Errorf("unknown command %q; pass list or record", command)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func list(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("list", flag.ExitOnError)
	contract := flags.String("contract", "", "contract to read")
	if err := flags.Parse(args); err != nil {
		return err
	}
	doc, err := openapi3.NewLoader().LoadFromFile(*contract)
	if err != nil {
		return fmt.Errorf("read the contract: %w", err)
	}
	pending, err := apideprecation.Pending(doc)
	if err != nil {
		return err
	}
	for _, op := range pending {
		for _, dead := range op.DeadReplacements {
			if _, err := fmt.Fprintf(stderr, "api-notice: %s names %s as its replacement, which is deprecated or not in the contract; correct the contract before you publish the notes\n", op, dead); err != nil {
				return err
			}
		}
	}
	_, err = io.WriteString(stdout, apideprecation.Announcement(pending))
	return err
}

func record(args []string, stdout, stderr io.Writer, now time.Time) error {
	flags := flag.NewFlagSet("record", flag.ExitOnError)
	contract := flags.String("contract", "", "contract to write the notices into")
	atTag := flags.String("at-tag", "", "contract at the release's tag")
	tag := flags.String("release", "", "tag of the release")
	answer := flags.String("github-release", "", "file with GitHub's JSON answer for the release")
	if err := flags.Parse(args); err != nil {
		return err
	}
	release, err := readRelease(*answer, *tag)
	if err != nil {
		return err
	}
	working, err := os.ReadFile(*contract)
	if err != nil {
		return err
	}
	tagged, err := os.ReadFile(*atTag)
	if err != nil {
		return err
	}
	result, err := apideprecation.Record(working, tagged, release, now)
	if err != nil {
		return err
	}
	if len(result.Dated) > 0 {
		if err := os.WriteFile(*contract, result.Contract, 0o600); err != nil { // #nosec G703 -- rewrites the file it read
			return err
		}
	}
	return report(stdout, stderr, *tag, result)
}

func readRelease(path, tag string) (release apideprecation.Release, err error) {
	file, err := os.Open(path)
	if err != nil {
		return release, err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	return apideprecation.ReadRelease(file, tag)
}

func report(stdout, stderr io.Writer, tag string, result apideprecation.Recording) error {
	for _, group := range []struct {
		out    io.Writer
		ops    []apideprecation.Operation
		reason string
	}{
		{stdout, result.Dated, "recorded " + tag},
		{stdout, result.MarkedLater, "no notice: not yet deprecated in " + tag + "; announce it in the next release"},
		{stderr, result.Unannounced, "no notice: the notes of " + tag + " do not list it with its operationId under \"" +
			apideprecation.AnnouncementHeading + "\"; announce it in the next release"},
	} {
		for _, op := range group.ops {
			if _, err := fmt.Fprintf(group.out, "%s (%s): %s\n", op, op.ID, group.reason); err != nil {
				return err
			}
		}
	}
	if len(result.Dated) == 0 {
		_, err := fmt.Fprintf(stdout, "%s adds no notice to the contract.\n", tag)
		return err
	}
	return nil
}
