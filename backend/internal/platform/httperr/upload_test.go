// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package httperr_test

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/margince/margince/backend/internal/platform/httperr"
)

const (
	uploadSpill = 1 << 10
	uploadLimit = 1 << 20
)

// serveUpload sends a file of the given size through a middleware that copies
// the request, and reports the temporary files that stay after the request.
func serveUpload(t *testing.T, size int, query string, handler func(w http.ResponseWriter, r *http.Request, temporary func() int)) (left int) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	temporary := func() int {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Errorf("reading the temp directory: %v", err)
		}
		return len(entries)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler(w, r.WithContext(r.Context()), temporary)
	}))
	defer server.Close()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "large.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(make([]byte, size)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	answer, err := server.Client().Post(server.URL+query, form.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	if err := answer.Body.Close(); err != nil {
		t.Fatal(err)
	}
	// Close waits for the handler to return.
	server.Close()
	return temporary()
}

func TestAnUploadKeepsItsTemporaryFilesUntilTheyAreRemoved(t *testing.T) {
	left := serveUpload(t, 4*uploadSpill, "", func(w http.ResponseWriter, r *http.Request, temporary func() int) {
		remove, err := httperr.ParseUpload(w, r, uploadLimit, uploadSpill)
		if err != nil {
			t.Errorf("parsing the upload: %v", err)
			return
		}
		defer remove()
		if got := temporary(); got != 1 {
			t.Errorf("%d temporary file(s) during the request, want 1", got)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("opening the file part: %v", err)
			return
		}
		defer func() {
			if err := file.Close(); err != nil {
				t.Errorf("closing the file part: %v", err)
			}
		}()
		if header.Size != 4*uploadSpill {
			t.Errorf("the file part holds %d bytes, want %d", header.Size, 4*uploadSpill)
		}
	})
	if left != 0 {
		t.Errorf("%d temporary file(s) stay after the request, want none", left)
	}
}

func TestAnUploadBeforeAnUnreadableQueryLeavesNoTemporaryFiles(t *testing.T) {
	left := serveUpload(t, 4*uploadSpill, "?name=%zz", func(w http.ResponseWriter, r *http.Request, _ func() int) {
		if _, err := httperr.ParseUpload(w, r, uploadLimit, uploadSpill); err == nil {
			t.Error("a query that cannot be read was accepted")
		}
		if r.MultipartForm == nil {
			t.Error("the form was not read, so this case proves nothing about its files")
		}
	})
	if left != 0 {
		t.Errorf("%d temporary file(s) stay after the request, want none", left)
	}
}

func TestAnUploadIsBoundedByItsLimit(t *testing.T) {
	left := serveUpload(t, uploadLimit+1, "", func(w http.ResponseWriter, r *http.Request, _ func() int) {
		_, err := httperr.ParseUpload(w, r, uploadLimit, uploadSpill)
		if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); !ok || tooLarge.Limit != uploadLimit {
			t.Errorf("err %v, want the limit of %d bytes", err, uploadLimit)
		}
	})
	if left != 0 {
		t.Errorf("%d temporary file(s) stay after the request, want none", left)
	}
}

func TestAnUploadUnderTheRouteCeilingKeepsTheBoundItWasGiven(t *testing.T) {
	left := serveUpload(t, uploadLimit+1, "", func(w http.ResponseWriter, r *http.Request, _ func() int) {
		r.Body = http.MaxBytesReader(w, r.Body, uploadLimit)
		_, err := httperr.ParseUploadUnderRouteCeiling(r, uploadSpill)
		if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); !ok || tooLarge.Limit != uploadLimit {
			t.Errorf("err %v, want the limit of %d bytes", err, uploadLimit)
		}
	})
	if left != 0 {
		t.Errorf("%d temporary file(s) stay after the request, want none", left)
	}
}
