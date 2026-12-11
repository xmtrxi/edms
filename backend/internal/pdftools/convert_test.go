package pdftools

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConvertValidatesTarget(t *testing.T) {
	for _, target := range []string{"", "html", "exe"} {
		opts := Options{Target: target}
		if err := opts.Validate(OpConvert, 1); err == nil {
			t.Fatalf("target %q should be refused", target)
		}
	}
	opts := Options{Target: " DOCX "}
	if err := opts.Validate(OpConvert, 1); err != nil || opts.Target != "docx" {
		t.Fatalf("target should be normalised, got %q (%v)", opts.Target, err)
	}
	if err := (&Options{Target: "pdf"}).Validate(OpConvert, 2); err == nil {
		t.Fatal("convert works on one document at a time")
	}
}

func TestCheckOutputMatchesTarget(t *testing.T) {
	zip := []byte("PK\x03\x04rest")
	cases := []struct {
		target string
		out    []byte
		ok     bool
	}{
		{"pdf", []byte("%PDF-1.7"), true},
		{"pdf", zip, false},
		{"docx", zip, true},
		{"docx", []byte("<html>error</html>"), false},
		{"pptx", zip, true},
		{"rtf", []byte(`{\rtf1\ansi hello}`), true},
		{"rtf", []byte("plain"), false},
		{"txt", []byte("hello"), true},
		{"txt", zip, false},
		{"md", zip, false},
		{"md", []byte(""), false},
	}
	for _, c := range cases {
		if err := CheckOutput(c.target, c.out); (err == nil) != c.ok {
			t.Errorf("CheckOutput(%s, %q) error = %v, want ok=%v", c.target, c.out, err, c.ok)
		}
	}
}

func TestRunConvertCallsStirlingWithPDFPart(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/convert/pdf/word" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}
		if got := r.FormValue("outputFormat"); got != "odt" {
			t.Errorf("outputFormat = %q", got)
		}
		file := r.MultipartForm.File["fileInput"]
		if len(file) != 1 || file[0].Header.Get("Content-Type") != "application/pdf" {
			t.Errorf("fileInput must be sent as application/pdf, got %v", file)
		}
		_, _ = io.WriteString(w, "PK\x03\x04odt")
	}))
	defer server.Close()
	out, err := New(server.URL, "", 0).Run(context.Background(), OpConvert, []Input{{Name: "a.pdf", Body: strings.NewReader("%PDF-1.4")}}, Options{Target: "odt"})
	if err != nil || !strings.HasPrefix(string(out), "PK") {
		t.Fatalf("convert = %q, %v", out, err)
	}
}
