package accounting

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) getOpeningBalance(w http.ResponseWriter, r *http.Request) {
	identity, _ := auth.IdentityFrom(r.Context())
	entry, err := h.service.getOpeningBalance(r.Context(), identity)
	h.respond(w, r, http.StatusOK, entry, err)
}

func (h *Handler) createOpeningBalance(w http.ResponseWriter, r *http.Request) {
	var input NewOpeningBalance
	if !h.decodeJournal(w, r, &input) {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	entry, err := h.service.createOpeningBalance(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, entry, err)
}

func (h *Handler) importOpeningBalances(w http.ResponseWriter, r *http.Request) {
	dryRun, err := parseCSVDryRun(r.URL.RawQuery)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	date, content, err := readOpeningBalanceUpload(w, r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	preview, entry, err := h.service.importOpeningBalances(r.Context(), identity, date, content, dryRun)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if dryRun {
		httpapi.WriteJSON(w, http.StatusOK, preview)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, entry)
}

func readOpeningBalanceUpload(w http.ResponseWriter, r *http.Request) (date, content string, err error) {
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
				return "", "", errCSVFile
			}
			content, err = readCSVPart(part)
			if err != nil {
				return "", "", err
			}
			hasFile = true
		case "opening_date":
			if hasDate || part.FileName() != "" {
				return "", "", fieldProblem("validation_failed", "Provide one opening_date form field", "opening_date")
			}
			value, err := io.ReadAll(io.LimitReader(part, int64(len(time.DateOnly)+1)))
			if err != nil || len(value) > len(time.DateOnly) {
				return "", "", fieldProblem("validation_failed", "Provide a Gregorian date in YYYY-MM-DD format", "opening_date")
			}
			date, hasDate = string(value), true
		default:
			return "", "", invalidForm
		}
	}
	if !hasFile {
		return "", "", errCSVFile
	}
	if !hasDate {
		return "", "", fieldProblem("validation_failed", "Provide the opening date", "opening_date")
	}
	return date, content, nil
}
