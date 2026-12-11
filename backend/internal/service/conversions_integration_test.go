package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xmtrxi/edms/internal/config"
	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/gotenberg"
	"github.com/xmtrxi/edms/internal/pdftools"
	"github.com/xmtrxi/edms/internal/storage/local"
)

func waitForPDFJob(t *testing.T, ctx context.Context, pdf *PDFService, userID, jobID string) *database.PDFJob {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		job, _ := pdf.Get(ctx, userID, jobID)
		if job != nil && (job.Status == database.PDFJobSucceeded || job.Status == database.PDFJobFailed) {
			return job
		}
	}
	t.Fatal("conversion job did not finish")
	return nil
}

func TestConvertCreatesNewDocumentWithTrail(t *testing.T) {
	auth := newTestAuth(t, nil)
	ctx := context.Background()
	ada, _ := auth.Register(ctx, RegisterInput{Email: "ada@example.com", Password: "correct horse"})
	user := string(ada.ID)
	actorCtx := WithActor(ctx, Actor{UserID: user, OrgID: ada.LastOrgID, OrgRole: database.MembershipRoleOwner})

	stirling := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/convert/pdf/word" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, "PK\x03\x04converted-docx")
	}))
	defer stirling.Close()
	office := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "%PDF-1.7 from office")
	}))
	defer office.Close()

	provider := local.New(t.TempDir())
	cfg := config.Config{StorageProvider: "local"}
	docs := NewDocumentService(cfg, auth.DB, provider, nil, nil, nil)
	previews := NewPreviewService(docs, provider, gotenberg.New(office.URL, time.Minute))
	pdf := NewPDFService(auth.DB, pdftools.New(stirling.URL, "", time.Minute), docs, NewVersionService(auth.DB, provider, docs), previews, nil, nil)

	source, _, err := docs.Upload(actorCtx, UploadInput{OrgID: ada.LastOrgID, OwnerID: user, Name: "Report.pdf", MimeType: "application/pdf", File: strings.NewReader("%PDF-1.4 original")})
	if err != nil {
		t.Fatal(err)
	}
	if source, err = docs.GetFor(actorCtx, user, "view", string(source.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := pdf.Create(actorCtx, user, PDFJobInput{Operation: pdftools.OpConvert, DocumentIDs: []string{string(source.ID)}, Options: pdftools.Options{Target: "pdf"}}); err == nil {
		t.Fatal("converting a PDF to PDF should be refused")
	}

	job, err := pdf.Create(actorCtx, user, PDFJobInput{Operation: pdftools.OpConvert, DocumentIDs: []string{string(source.ID)}, Options: pdftools.Options{Target: "docx"}})
	if err != nil {
		t.Fatal(err)
	}
	done := waitForPDFJob(t, actorCtx, pdf, user, string(job.ID))
	if done.Status != database.PDFJobSucceeded || done.ResultDocumentID == "" || done.ResultDocumentID == string(source.ID) {
		t.Fatalf("job = %+v", done)
	}

	copyDoc, err := docs.GetFor(actorCtx, user, "view", done.ResultDocumentID)
	if err != nil {
		t.Fatal(err)
	}
	from, _ := copyDoc.Metadata["converted_from"].(map[string]any)
	if copyDoc.Name != "Report.docx" || copyDoc.Metadata["source"] != "conversion" || from["document_id"] != string(source.ID) {
		t.Fatalf("copy = %s, metadata %v", copyDoc.Name, copyDoc.Metadata)
	}

	after, _ := docs.GetFor(actorCtx, user, "view", string(source.ID))
	if after.StoragePath != source.StoragePath || after.Checksum != source.Checksum || after.VersionCount != source.VersionCount {
		t.Fatalf("the source document must be left untouched: before %s %s v%d, after %s %s v%d", source.StoragePath, source.Checksum, source.VersionCount, after.StoragePath, after.Checksum, after.VersionCount)
	}

	trail, err := pdf.Conversions(actorCtx, user, string(source.ID))
	if err != nil || len(trail.Copies) != 1 || trail.Copies[0].DocumentID != string(copyDoc.ID) || trail.DerivedFrom != nil {
		t.Fatalf("source trail = %+v, %v", trail, err)
	}
	back, err := pdf.Conversions(actorCtx, user, done.ResultDocumentID)
	if err != nil || back.DerivedFrom == nil || !back.DerivedFrom.Visible || back.DerivedFrom.DocumentID != string(source.ID) || back.DerivedFrom.Target != "docx" {
		t.Fatalf("copy trail = %+v, %v", back, err)
	}

	noStirling := NewPDFService(auth.DB, nil, docs, NewVersionService(auth.DB, provider, docs), previews, nil, nil)
	notes, _, err := docs.Upload(actorCtx, UploadInput{OrgID: ada.LastOrgID, OwnerID: user, Name: "Notes.docx", MimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", File: strings.NewReader("PK\x03\x04word")})
	if err != nil {
		t.Fatal(err)
	}
	if targets := noStirling.ConvertTargets(notes); len(targets) != 1 || targets[0] != "pdf" {
		t.Fatalf("without Stirling only PDF should be offered, got %v", targets)
	}
	toPDF, err := noStirling.Create(actorCtx, user, PDFJobInput{Operation: pdftools.OpConvert, DocumentIDs: []string{string(notes.ID)}, Options: pdftools.Options{Target: "pdf"}})
	if err != nil {
		t.Fatal(err)
	}
	if finished := waitForPDFJob(t, actorCtx, noStirling, user, string(toPDF.ID)); finished.Status != database.PDFJobSucceeded {
		t.Fatalf("office to PDF without Stirling failed: %s", finished.Error)
	}
}
