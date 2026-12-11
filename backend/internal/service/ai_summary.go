package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/surrealdb/surrealdb.go"

	applicationai "github.com/xmtrxi/edms/internal/ai"
	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/storage"
)

const (
	summaryJobKind     = "document_summary"
	summaryChunkChars  = 14_000
	summaryMaxChunks   = 8
	summaryMaxTextRead = summaryChunkChars * summaryMaxChunks
)

var ErrNoDocumentText = errors.New("this document has no readable text yet; wait for text extraction to finish")

// DocumentInsight is a structured summary of one document.
type DocumentInsight struct {
	DocumentType string          `json:"document_type,omitempty"`
	Summary      string          `json:"summary"`
	KeyPoints    []string        `json:"key_points"`
	Dates        []InsightDate   `json:"dates"`
	Parties      []InsightParty  `json:"parties"`
	ActionItems  []InsightAction `json:"action_items"`
}

type InsightDate struct {
	Date        string `json:"date"`
	Description string `json:"description"`
}

type InsightParty struct {
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

type InsightAction struct {
	Task  string `json:"task"`
	Owner string `json:"owner,omitempty"`
	Due   string `json:"due,omitempty"`
}

// DocumentSummary is a stored insight with what it was generated from.
type DocumentSummary struct {
	DocumentID   string          `json:"document_id"`
	DocumentName string          `json:"document_name"`
	Insight      DocumentInsight `json:"insight"`
	Partial      bool            `json:"partial"`
	GeneratedAt  time.Time       `json:"generated_at"`
}

// WithStorage lets the assistant read full extracted text kept in storage.
func (s *AIService) WithStorage(provider storage.Provider) *AIService {
	s.storage = provider
	return s
}

// DocumentSummary returns the stored summary of the document's current
// version, or nil when none has been generated.
func (s *AIService) DocumentSummary(ctx context.Context, userID, documentID string) (*DocumentSummary, error) {
	doc, err := s.viewableDocument(ctx, userID, documentID)
	if err != nil {
		return nil, err
	}
	return s.cachedSummary(ctx, doc)
}

// SummarizeDocument generates a structured summary of a document the user
// can open and stores it for the document's current version.
func (s *AIService) SummarizeDocument(ctx context.Context, userID, documentID string) (*DocumentSummary, error) {
	doc, err := s.viewableDocument(ctx, userID, documentID)
	if err != nil {
		return nil, err
	}
	ctx = WithAIOrg(ctx, doc.OrgID)
	text, err := s.documentText(ctx, string(doc.ID))
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, ErrNoDocumentText
	}
	chunks := splitText(text, summaryChunkChars)
	partial := len(chunks) > summaryMaxChunks
	if partial {
		chunks = chunks[:summaryMaxChunks]
	}
	insight, err := s.summarizeChunks(ctx, doc.Name, chunks)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	result := &DocumentSummary{DocumentID: string(doc.ID), DocumentName: doc.Name, Insight: *insight, Partial: partial, GeneratedAt: now}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	var stored map[string]any
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, err
	}
	_, _ = surrealdb.Create[database.AIJob](ctx, s.db, "ai_jobs", map[string]any{
		"user_id": userID, "kind": summaryJobKind, "status": "completed", "document_ids": []string{string(doc.ID)},
		"input": map[string]any{"fingerprint": summaryFingerprint(doc)}, "result": stored,
		"created_at": now, "completed_at": now,
	})
	return result, nil
}

func (s *AIService) summarizeChunks(ctx context.Context, name string, chunks []string) (*DocumentInsight, error) {
	if len(chunks) == 1 {
		return s.insightFrom(ctx, summaryPrompt(name, "Document text:\n"+chunks[0]))
	}
	notes := make([]string, 0, len(chunks))
	for i, chunk := range chunks {
		note, err := s.provider.Complete(ctx, fmt.Sprintf(
			"You are reading part %d of %d of the document %q. Write concise notes of every fact that matters: decisions, obligations, amounts, dates, people and organizations, deadlines and requested actions. Plain text, no preamble.\n\nText:\n%s",
			i+1, len(chunks), name, chunk))
		if err != nil {
			return nil, err
		}
		notes = append(notes, fmt.Sprintf("Notes on part %d:\n%s", i+1, note))
	}
	return s.insightFrom(ctx, summaryPrompt(name, "Notes taken from each part of the document, in order:\n"+strings.Join(notes, "\n\n")))
}

func (s *AIService) insightFrom(ctx context.Context, prompt string) (*DocumentInsight, error) {
	reply, err := s.provider.Complete(ctx, prompt)
	if err != nil {
		return nil, err
	}
	var insight DocumentInsight
	if err := json.Unmarshal([]byte(jsonObject(reply)), &insight); err != nil {
		retry, retryErr := s.provider.Complete(ctx, prompt+"\n\nYour previous reply was not valid JSON. Reply with the JSON object only.")
		if retryErr != nil {
			return nil, retryErr
		}
		if err := json.Unmarshal([]byte(jsonObject(retry)), &insight); err != nil {
			return nil, fmt.Errorf("the AI model did not return a usable summary; try again or choose another model")
		}
	}
	insight.normalize()
	return &insight, nil
}

func summaryPrompt(name, body string) string {
	return `Summarize the document below for a busy office worker. Use only facts stated in the document; never invent names, dates or amounts.
Reply with only a JSON object in this shape:
{"document_type": "e.g. contract, invoice, letter, report, minutes, policy",
 "summary": "3-5 sentence overview",
 "key_points": ["the most important facts, decisions, amounts and obligations; at most 8"],
 "dates": [{"date": "as written or ISO", "description": "what happens then"}],
 "parties": [{"name": "person or organization", "role": "their role"}],
 "action_items": [{"task": "what must be done", "owner": "who, if stated", "due": "when, if stated"}]}
Use empty arrays when the document has none.

Document name: ` + name + "\n\n" + body
}

func (i *DocumentInsight) normalize() {
	i.Summary = strings.TrimSpace(i.Summary)
	if i.KeyPoints == nil {
		i.KeyPoints = []string{}
	}
	if i.Dates == nil {
		i.Dates = []InsightDate{}
	}
	if i.Parties == nil {
		i.Parties = []InsightParty{}
	}
	if i.ActionItems == nil {
		i.ActionItems = []InsightAction{}
	}
}

// jsonObject returns the outermost JSON object in a model reply, which may
// wrap it in a code fence or text.
func jsonObject(reply string) string {
	clean := applicationai.StripCodeFence(reply)
	start, end := strings.IndexByte(clean, '{'), strings.LastIndexByte(clean, '}')
	if start >= 0 && end > start {
		return clean[start : end+1]
	}
	return clean
}

func (s *AIService) viewableDocument(ctx context.Context, userID, documentID string) (*database.Document, error) {
	rid, err := database.ParseRecordID(documentID)
	if err != nil {
		return nil, ErrDocumentNotFound
	}
	doc, err := surrealdb.Select[database.Document](ctx, s.db, rid)
	if err != nil || doc == nil || doc.ID == "" {
		return nil, ErrDocumentNotFound
	}
	if allowed, accessErr := NewAccessService(s.db).CanDocument(ctx, userID, "view", doc); accessErr != nil || !allowed {
		return nil, ErrDocumentNotFound
	}
	return doc, nil
}

func (s *AIService) cachedSummary(ctx context.Context, doc *database.Document) (*DocumentSummary, error) {
	jobs, err := queryRows[database.AIJob](ctx, s.db,
		"SELECT * FROM ai_jobs WHERE kind = $kind AND status = 'completed' AND document_ids CONTAINS $id AND input.fingerprint = $fingerprint ORDER BY created_at DESC LIMIT 1",
		map[string]any{"kind": summaryJobKind, "id": string(doc.ID), "fingerprint": summaryFingerprint(doc)})
	if err != nil || len(jobs) == 0 {
		return nil, err
	}
	encoded, err := json.Marshal(jobs[0].Result)
	if err != nil {
		return nil, err
	}
	var summary DocumentSummary
	if err := json.Unmarshal(encoded, &summary); err != nil {
		return nil, nil
	}
	summary.DocumentName = doc.Name
	summary.GeneratedAt = jobs[0].CreatedAt
	summary.Insight.normalize()
	return &summary, nil
}

func (s *AIService) documentText(ctx context.Context, documentID string) (string, error) {
	extractions, err := queryRows[database.DocumentExtraction](ctx, s.db,
		"SELECT * FROM document_extractions WHERE document_id = $id ORDER BY updated_at DESC LIMIT 1", map[string]any{"id": documentID})
	if err != nil || len(extractions) == 0 {
		return "", err
	}
	extraction := extractions[0]
	if path := metadataString(extraction.Metadata, "full_text_path", ""); path != "" && s.storage != nil {
		if reader, err := s.storage.Download(ctx, path); err == nil {
			defer func() { _ = reader.Close() }()
			if body, err := io.ReadAll(io.LimitReader(reader, summaryMaxTextRead+summaryChunkChars)); err == nil && len(body) > 0 {
				return string(body), nil
			}
		}
	}
	return extraction.Text, nil
}

func summaryFingerprint(doc *database.Document) string {
	return doc.CurrentVersionID + "|" + doc.Checksum
}

// splitText cuts text into pieces of at most size bytes, preferring
// paragraph and line breaks so sentences stay whole.
func splitText(text string, size int) []string {
	text = strings.TrimSpace(text)
	var chunks []string
	for len(text) > size {
		cut := strings.LastIndex(text[:size], "\n\n")
		if cut < size/2 {
			cut = strings.LastIndexByte(text[:size], '\n')
		}
		if cut < size/2 {
			cut = strings.LastIndex(text[:size], ". ")
		}
		if cut < size/2 {
			cut = size
			for cut > 0 && !utf8.RuneStart(text[cut]) {
				cut--
			}
		}
		chunks = append(chunks, strings.TrimSpace(text[:cut]))
		text = strings.TrimSpace(text[cut:])
	}
	if text != "" {
		chunks = append(chunks, text)
	}
	return chunks
}
