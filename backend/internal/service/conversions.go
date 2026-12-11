package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/hibiken/asynq"

	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/pdftools"
)

// ConversionSource is the document a converted copy came from.
type ConversionSource struct {
	Visible         bool      `json:"visible"`
	DocumentID      string    `json:"document_id,omitempty"`
	Name            string    `json:"name,omitempty"`
	MimeType        string    `json:"mime_type,omitempty"`
	Version         int       `json:"version,omitempty"`
	VersionID       string    `json:"version_id,omitempty"`
	Target          string    `json:"target"`
	ConvertedBy     string    `json:"converted_by,omitempty"`
	ConvertedByName string    `json:"converted_by_name,omitempty"`
	ConvertedAt     time.Time `json:"converted_at"`
}

// ConversionCopy is a document converted from the one being viewed.
type ConversionCopy struct {
	DocumentID      string    `json:"document_id"`
	Name            string    `json:"name"`
	MimeType        string    `json:"mime_type"`
	Target          string    `json:"target"`
	Version         int       `json:"version,omitempty"`
	ConvertedByName string    `json:"converted_by_name,omitempty"`
	ConvertedAt     time.Time `json:"converted_at"`
}

// ConversionTrail is where a document came from, what was made from it, and
// which formats it can be converted to.
type ConversionTrail struct {
	DerivedFrom *ConversionSource `json:"derived_from"`
	Copies      []ConversionCopy  `json:"copies"`
	Targets     []string          `json:"targets"`
}

// finishConversion turns the source's PDF rendition into the target format
// and stores it as a new document that records where it came from.
func (s *PDFService) finishConversion(ctx context.Context, job *database.PDFJob, source *database.Document, rendition io.Reader, opts pdftools.Options) error {
	target := pdftools.ConvertTargets[opts.Target]
	var out []byte
	var err error
	if target.NeedsServer() {
		if s.client == nil {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, ErrPDFToolsDisabled)
		}
		out, err = s.client.Run(ctx, pdftools.OpConvert, []pdftools.Input{{Name: source.Name, Body: rendition}}, opts)
	} else {
		out, err = io.ReadAll(rendition)
		if err == nil {
			err = pdftools.CheckOutput(opts.Target, out)
		}
	}
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	doc, _, err := s.docs.Upload(ctx, UploadInput{
		OrgID: job.OrgID, OwnerID: job.UserID, FolderID: job.FolderID, Name: job.OutputName, MimeType: target.MimeType,
		File: bytes.NewReader(out),
		Metadata: map[string]any{
			"source": "conversion",
			"target": opts.Target,
			"converted_from": map[string]any{
				"document_id": string(source.ID), "version_id": source.CurrentVersionID, "version": max(source.VersionCount, 1),
				"name": source.Name, "mime_type": source.MimeType,
			},
			"pdf_job_id":   string(job.ID),
			"converted_by": job.UserID,
			"converted_at": now.Format(time.RFC3339),
		},
	})
	if err != nil {
		return err
	}
	s.update(ctx, job, map[string]any{"status": database.PDFJobSucceeded, "result_document_id": string(doc.ID), "completed_at": now})
	_ = writeAudit(ctx, s.db, job.UserID, "document.converted", "document", string(doc.ID), map[string]any{
		"source_document_id": string(source.ID), "source_version_id": source.CurrentVersionID,
		"result_document_id": string(doc.ID), "target": opts.Target, "pdf_job_id": string(job.ID),
	})
	return nil
}

// Conversions returns a document's conversion trail as the user may see it.
func (s *PDFService) Conversions(ctx context.Context, userID, documentID string) (*ConversionTrail, error) {
	doc, err := s.docs.GetFor(ctx, userID, "view", documentID)
	if err != nil {
		return nil, err
	}
	trail := &ConversionTrail{Copies: []ConversionCopy{}, Targets: s.ConvertTargets(doc)}
	people := newPeople(s.db)

	if from, ok := doc.Metadata["converted_from"].(map[string]any); ok && doc.Metadata["source"] == "conversion" {
		source := &ConversionSource{Target: stringOf(doc.Metadata["target"]), ConvertedAt: parseTime(doc.Metadata["converted_at"], doc.CreatedAt)}
		if by := stringOf(doc.Metadata["converted_by"]); by != "" {
			source.ConvertedBy, source.ConvertedByName = by, people.get(ctx, by).Name
		}
		if original, err := s.docs.GetFor(ctx, userID, "view", stringOf(from["document_id"])); err == nil {
			source.Visible = true
			source.DocumentID, source.Name, source.MimeType = string(original.ID), stringOf(from["name"]), stringOf(from["mime_type"])
			source.VersionID, source.Version = stringOf(from["version_id"]), intOf(from["version"])
		}
		trail.DerivedFrom = source
	}

	copies, err := queryRows[database.Document](ctx, s.db,
		"SELECT * FROM documents WHERE metadata.source = 'conversion' AND metadata.converted_from.document_id = $id AND status != $trashed ORDER BY created_at DESC LIMIT 50",
		map[string]any{"id": string(doc.ID), "trashed": database.DocumentStatusTrashed})
	if err != nil {
		return nil, err
	}
	for i := range copies {
		item := &copies[i]
		if allowed, err := s.docs.access.CanDocument(ctx, userID, "view", item); err != nil || !allowed {
			continue
		}
		from, _ := item.Metadata["converted_from"].(map[string]any)
		entry := ConversionCopy{
			DocumentID: string(item.ID), Name: item.Name, MimeType: item.MimeType, Target: stringOf(item.Metadata["target"]),
			Version: intOf(from["version"]), ConvertedAt: parseTime(item.Metadata["converted_at"], item.CreatedAt),
		}
		if by := stringOf(item.Metadata["converted_by"]); by != "" {
			entry.ConvertedByName = people.get(ctx, by).Name
		}
		trail.Copies = append(trail.Copies, entry)
	}
	return trail, nil
}

func stringOf(value any) string {
	text, _ := value.(string)
	return text
}

func intOf(value any) int {
	switch number := value.(type) {
	case int:
		return number
	case int64:
		return int(number)
	case uint64:
		return int(number)
	case float64:
		return int(number)
	}
	return 0
}

func parseTime(value any, fallback time.Time) time.Time {
	switch at := value.(type) {
	case time.Time:
		return at
	case string:
		if parsed, err := time.Parse(time.RFC3339, at); err == nil {
			return parsed
		}
	}
	return fallback
}
