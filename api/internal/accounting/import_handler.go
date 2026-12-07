package accounting

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func (h *Handler) importCSV(preview bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			h.fail(w, r, problem("validation_failed", "Provide valid query parameters"))
			return
		}
		if values, ok := query["dry_run"]; ok && (len(values) != 1 || (values[0] != "true" && values[0] != "false")) {
			h.fail(w, r, fieldProblem("validation_failed", "dry_run must be true or false", "dry_run"))
			return
		}
		content, err := readCSVUpload(w, r)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		entries, err := readCSV(content)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		identity, _ := auth.IdentityFrom(r.Context())
		report, err := h.service.importChart(r.Context(), identity, entries, !preview && query.Get("dry_run") != "true")
		h.respond(w, r, http.StatusOK, report, err)
	}
}

func readCSVUpload(w http.ResponseWriter, r *http.Request) (string, error) {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", problem("validation_failed", "Provide a valid CSV upload")
	}
	switch mediaType {
	case "multipart/form-data":
		return readCSVFile(w, r)
	case "application/json":
		// Older clients send the CSV as a JSON string, which may expand when escaped.
		var body struct {
			CSV string `json:"csv"`
		}
		if err := httpapi.DecodeJSONLimit(w, r, &body, maxCSVBytes*6+1024); err != nil {
			return "", problem("validation_failed", "Provide a valid CSV request")
		}
		return body.CSV, nil
	default:
		return "", problem("validation_failed", "Upload the CSV in the file field")
	}
}

func readCSVFile(w http.ResponseWriter, r *http.Request) (string, error) {
	// Allow space for the multipart headers and boundaries outside the file limit.
	r.Body = http.MaxBytesReader(w, r.Body, maxCSVBytes+(64<<10))
	invalidFile := problem("validation_failed", "Upload one CSV file in the file field")
	form, err := r.MultipartReader()
	if err != nil {
		return "", invalidFile
	}
	file, err := form.NextPart()
	if err != nil || file.FormName() != "file" || file.FileName() == "" {
		return "", invalidFile
	}
	content, err := io.ReadAll(io.LimitReader(file, maxCSVBytes+1))
	if len(content) > maxCSVBytes {
		return "", errCSVTooLarge
	}
	if err != nil {
		return "", invalidFile
	}
	if _, err := form.NextPart(); !errors.Is(err, io.EOF) {
		return "", invalidFile
	}
	return string(content), nil
}

func (h *Handler) exportCSV(w http.ResponseWriter, r *http.Request) {
	identity, _ := auth.IdentityFrom(r.Context())
	data, err := h.service.exportChart(r.Context(), identity)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="chart-of-accounts.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (h *Handler) templates(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.listTemplates(r.Context())
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) applyTemplate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key string `json:"template_key"`
	}
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide a valid template request"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	report, err := h.service.applyTemplate(r.Context(), identity, body.Key)
	h.respond(w, r, http.StatusOK, report, err)
}

func (h *Handler) applyLegacyTemplate(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	switch key {
	case "standard":
		key = "trading"
	case "services":
		key = "service"
	}
	identity, _ := auth.IdentityFrom(r.Context())
	report, err := h.service.applyTemplate(r.Context(), identity, key)
	h.respond(w, r, http.StatusOK, report, err)
}
