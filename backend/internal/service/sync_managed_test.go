package service

import "testing"

func TestIsManagedPath(t *testing.T) {
	cases := map[string]bool{
		"orgs/a/documents/doc_1/original.pdf":         false,
		"sc/abc/orgs/a/documents/doc_1/original.docx": false,
		"orgs/a/documents/doc_1/versions/v2.docx":     true,
		"orgs/a/documents/doc_1/preview-v2.pdf":       true,
		"sc/abc/orgs/a/documents/doc_1/preview-x.pdf": true,
		"documents/doc_1/versions/v3.pdf":             true,
		"m365-working/doc/user/report.docx":           true,
		"sc/abc/esign/org/env/source.pdf":             true,
		"Finance/2024/Invoice 12.pdf":                 false,
		"sc/abc/Contracts/Acme/documents/notes.txt":   false,
	}
	for path, want := range cases {
		if got := isManagedPath(path); got != want {
			t.Errorf("isManagedPath(%q) = %v, want %v", path, got, want)
		}
	}
}
