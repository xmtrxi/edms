package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/gotenberg"
	"github.com/xmtrxi/edms/internal/storage/local"
)

func TestPreviewFallsBackWhenConversionTimesOut(t *testing.T) {
	converter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
	}))
	defer converter.Close()
	ctx := context.Background()
	files := local.New(t.TempDir())
	for _, p := range []string{"docs/report.docx", "docs/sheet.xlsx"} {
		if err := files.Upload(ctx, p, strings.NewReader("PK-office-bytes")); err != nil {
			t.Fatal(err)
		}
	}
	previews := NewPreviewService(nil, files, gotenberg.New(converter.URL, 5*time.Second))

	docx, err := previews.Rendition(ctx, &database.Document{Name: "Report.docx", MimeType: docxMIME, StoragePath: "docs/report.docx", Checksum: "a"})
	if err != nil {
		t.Fatalf("a Word file should fall back to browser rendering, got %v", err)
	}
	_ = docx.Body.Close()
	if docx.Kind != PreviewDocx || !strings.Contains(docx.Fallback, "503") {
		t.Fatalf("got kind %q fallback %q", docx.Kind, docx.Fallback)
	}

	_, err = previews.Rendition(ctx, &database.Document{Name: "Sheet.xlsx", MimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", StoragePath: "docs/sheet.xlsx", Checksum: "b"})
	var failed *PreviewFailedError
	if !errors.As(err, &failed) || !strings.Contains(err.Error(), "503") {
		t.Fatalf("a spreadsheet should report why conversion failed, got %v", err)
	}
}
