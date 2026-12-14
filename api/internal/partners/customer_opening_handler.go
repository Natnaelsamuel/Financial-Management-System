package partners

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"time"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

const maxCSVBytes = 2 << 20
const maxCSVRequestBytes = maxCSVBytes + (64 << 10)

func (h *Handler) checkCustomerOpeningBalances(w http.ResponseWriter, r *http.Request) {
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CheckCustomerOpeningBalances(r.Context(), identity)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) importCustomerOpeningBalances(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid query parameters"))
		return
	}
	dryRun := false
	if values, ok := query["dry_run"]; ok {
		if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
			h.fail(w, r, fieldProblem("validation_failed", "dry_run must be true or false", "dry_run"))
			return
		}
		dryRun = values[0] == "true"
	}

	date, content, err := readCustomerOpeningUpload(w, r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	preview, imported, err := h.service.ImportCustomerOpeningBalances(r.Context(), identity, date, content, dryRun)
	if err != nil {
		h.failWithDetails(w, r, err)
		return
	}
	if dryRun {
		httpapi.WriteJSON(w, http.StatusOK, preview)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, imported)
}

func (h *Handler) failWithDetails(w http.ResponseWriter, r *http.Request, err error) {
	var detailed detailedError
	if errors.As(err, &detailed) {
		httpapi.WriteErrorDetails(w, r, http.StatusBadRequest, detailed.issue.Code, detailed.issue.Message, detailed.details)
		return
	}
	h.fail(w, r, err)
}

func readCustomerOpeningUpload(w http.ResponseWriter, r *http.Request) (date, content string, err error) {
	invalidForm := problem("validation_failed", "Upload one CSV file and one opening_date form field")
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		return "", "", invalidForm
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCSVRequestBytes)
	form, err := r.MultipartReader()
	if err != nil {
		return "", "", invalidForm
	}
	var hasFile, hasDate bool
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", "", invalidForm
		}
		switch part.FormName() {
		case "file":
			if hasFile || part.FileName() == "" {
				return "", "", problem("validation_failed", "Upload one CSV file in the file field")
			}
			raw, err := io.ReadAll(io.LimitReader(part, maxCSVBytes+1))
			if len(raw) > maxCSVBytes {
				return "", "", problem("validation_failed", "CSV file exceeds the 2 MiB limit")
			}
			if err != nil {
				return "", "", problem("validation_failed", "Upload one CSV file in the file field")
			}
			content, hasFile = string(raw), true
		case "opening_date":
			if hasDate || part.FileName() != "" {
				return "", "", fieldProblem("validation_failed", "Provide one opening_date form field", "opening_date")
			}
			val, err := io.ReadAll(io.LimitReader(part, int64(len(time.DateOnly)+1)))
			if err != nil || len(val) > len(time.DateOnly) {
				return "", "", fieldProblem("validation_failed", "Provide a Gregorian date in YYYY-MM-DD format", "opening_date")
			}
			date, hasDate = string(val), true
		default:
			return "", "", invalidForm
		}
	}
	if !hasFile {
		return "", "", problem("validation_failed", "Upload one CSV file in the file field")
	}
	if !hasDate {
		return "", "", fieldProblem("validation_failed", "Provide the opening date", "opening_date")
	}
	return date, content, nil
}
