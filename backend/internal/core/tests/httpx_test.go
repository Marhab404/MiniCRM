package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
)

func TestWriteProblem(t *testing.T) {
	rec := httptest.NewRecorder()
	err := core.WriteProblem(rec, core.ProblemDetail{
		Status: http.StatusBadRequest,
		Detail: "Invalid input",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json; charset=utf-8" {
		t.Fatalf("unexpected content-type: %q", ct)
	}

	var got core.ProblemDetail
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("failed to decode body: %v", err)
	}
	if got.Title != "Bad Request" || got.Detail != "Invalid input" {
		t.Fatalf("unexpected problem payload: %+v", got)
	}
}

func TestDecodeJSONRejectsUnknownFields(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok","extra":1}`))
	rec := httptest.NewRecorder()

	var dst payload
	if err := core.DecodeJSON(rec, req, 1024, &dst); err == nil {
		t.Fatal("expected error when unknown field is present")
	}
}
