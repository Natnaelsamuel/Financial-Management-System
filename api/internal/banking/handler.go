package banking

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

type CompanyMiddleware interface {
	LoadMembership(http.Handler) http.Handler
	RequireUsableCompany(http.Handler) http.Handler
	RequireRole(...string) func(http.Handler) http.Handler
}

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) Register(router chi.Router, authenticate func(http.Handler) http.Handler, companies CompanyMiddleware) {
	tenant := router.With(authenticate, requireTenantUser, companies.LoadMembership, companies.RequireUsableCompany)
	members := tenant.With(companies.RequireRole(company.Admin, company.Finance))
	memberWrites := members.With(auth.RequireCSRF)
	admins := tenant.With(companies.RequireRole(company.Admin))
	adminWrites := admins.With(auth.RequireCSRF)

	members.Get("/api/v1/bank-accounts", h.listBankAccounts)
	members.Get("/api/v1/bank-accounts/{id}", h.getBankAccount)
	members.Get("/api/v1/bank-accounts/{id}/balance", h.getBankAccountBalance)
	adminWrites.Post("/api/v1/bank-accounts", h.createBankAccount)
	adminWrites.Patch("/api/v1/bank-accounts/{id}", h.updateBankAccount)
	adminWrites.Post("/api/v1/bank-accounts/{id}/deactivate", h.setBankAccountActive(false))
	adminWrites.Post("/api/v1/bank-accounts/{id}/reactivate", h.setBankAccountActive(true))

	members.Get("/api/v1/bank-transactions", h.listBankTransactions)
	members.Get("/api/v1/bank-transactions/{id}", h.getBankTransaction)
	memberWrites.Post("/api/v1/bank-transactions", h.createBankTransaction)
	memberWrites.Put("/api/v1/bank-transactions/{id}", h.updateBankTransaction)
	memberWrites.Delete("/api/v1/bank-transactions/{id}", h.deleteBankTransaction)
	memberWrites.Post("/api/v1/bank-transactions/{id}/post", h.postBankTransaction)
	adminWrites.Post("/api/v1/bank-transactions/{id}/void", h.voidBankTransaction)

	memberWrites.Put("/api/v1/bank-accounts/{id}/import-profile", h.saveImportProfile)
	memberWrites.Post("/api/v1/bank-accounts/{id}/statements/import", h.importBankStatement)
	members.Get("/api/v1/bank-accounts/{id}/statements", h.listBankStatements)
	members.Get("/api/v1/bank-statements/{id}", h.getBankStatement)
	memberWrites.Patch("/api/v1/bank-statement-lines/{id}", h.updateStatementLineStatus)
	memberWrites.Delete("/api/v1/bank-statements/{id}", h.deleteBankStatement)

	admins.Get("/api/v1/bank-accounts/{id}/reconciliation-setup", h.getReconciliationSetup)
	adminWrites.Put("/api/v1/bank-accounts/{id}/reconciliation-setup", h.setReconciliationSetup)
	adminWrites.Post("/api/v1/bank-accounts/{id}/opening-items", h.createOpeningItem)
	adminWrites.Delete("/api/v1/opening-items/{id}", h.deleteOpeningItem)
	adminWrites.Post("/api/v1/bank-accounts/{id}/reconciliation-setup/activate", h.activateReconciliationSetup)

	memberWrites.Post("/api/v1/bank-accounts/{id}/reconciliations", h.createReconciliation)
	members.Get("/api/v1/bank-accounts/{id}/reconciliations", h.listReconciliations)
	members.Get("/api/v1/reconciliations/{id}", h.getReconciliation)
	memberWrites.Put("/api/v1/reconciliations/{id}", h.updateReconciliation)
	memberWrites.Post("/api/v1/reconciliations/{id}/items", h.updateReconciliationItems)
	memberWrites.Post("/api/v1/reconciliations/{id}/complete", h.completeReconciliation)
	memberWrites.Delete("/api/v1/reconciliations/{id}", h.deleteReconciliation)
	adminWrites.Post("/api/v1/reconciliations/{id}/undo", h.undoReconciliation)

	members.Get("/api/v1/reconciliations/{id}/suggestions", h.getMatchSuggestions)
	memberWrites.Post("/api/v1/reconciliations/{id}/suggestions/accept", h.acceptMatchSuggestions)
	memberWrites.Post("/api/v1/reconciliations/{id}/match", h.manualMatchStatementLine)
	memberWrites.Post("/api/v1/bank-statement-lines/{id}/create-transaction", h.createTransactionFromStatementLine)

	members.Get("/api/v1/bank-accounts/{id}/register", h.getBankRegister)
	members.Get("/api/v1/bank-accounts/{id}/register/pdf", h.getBankRegisterPDF)
	members.Get("/api/v1/reports/outstanding-items", h.getOutstandingItemsReport)
	members.Get("/api/v1/reconciliations/{id}/report", h.getReconciliationReport)
	members.Get("/api/v1/reconciliations/{id}/pdf", h.getReconciliationPDF)
	members.Get("/api/v1/bank-transactions/{id}/pdf", h.getBankTransactionPDF)
	members.Get("/api/v1/reports/cash-position", h.getCashPositionReport)
}

func requireTenantUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := audit.ActorFrom(r.Context())
		if actor.IsPlatform {
			httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "Platform admins cannot access company banking data")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) listBankAccounts(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	kind := query.Get("kind")
	if kind != "" && kind != "bank" && kind != "cash" {
		h.fail(w, r, fieldProblem("validation_failed", "kind must be bank or cash", "kind"))
		return
	}
	var isActive *bool
	switch query.Get("is_active") {
	case "":
	case "true":
		v := true
		isActive = &v
	case "false":
		v := false
		isActive = &v
	default:
		h.fail(w, r, fieldProblem("validation_failed", "is_active must be true or false", "is_active"))
		return
	}
	search := strings.TrimSpace(query.Get("q"))
	if strings.ContainsRune(search, 0) {
		h.fail(w, r, fieldProblem("validation_failed", "Search must be valid text", "q"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListBankAccounts(r.Context(), identity, kind, isActive, search, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getBankAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetBankAccount(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createBankAccount(w http.ResponseWriter, r *http.Request) {
	var input NewBankAccount
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid bank account fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateBankAccount(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateBankAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input UpdateBankAccountInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid bank account fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateBankAccount(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) setBankAccountActive(active bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.id(w, r)
		if !ok {
			return
		}
		identity, _ := auth.IdentityFrom(r.Context())
		result, err := h.service.SetBankAccountActive(r.Context(), identity, id, active)
		h.respond(w, r, http.StatusOK, result, err)
	}
}

func (h *Handler) getBankAccountBalance(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	asOf := time.Now().UTC().Truncate(24 * time.Hour)
	if raw := strings.TrimSpace(r.URL.Query().Get("as_of")); raw != "" {
		parsed, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "as_of must be a valid YYYY-MM-DD date", "as_of"))
			return
		}
		asOf = parsed
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetBankAccountBalance(r.Context(), identity, id, asOf)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) listBankTransactions(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, size, err := httpapi.Pagination(query)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	filters := bankTxnFilters{
		kind:   query.Get("kind"),
		status: query.Get("status"),
		search: strings.TrimSpace(query.Get("q")),
	}
	if filters.kind != "" && filters.kind != "deposit" && filters.kind != "withdrawal" && filters.kind != "transfer" {
		h.fail(w, r, fieldProblem("validation_failed", "kind must be deposit, withdrawal, or transfer", "kind"))
		return
	}
	if filters.status != "" && filters.status != "draft" && filters.status != "posted" && filters.status != "void" {
		h.fail(w, r, fieldProblem("validation_failed", "status must be draft, posted, or void", "status"))
		return
	}
	if raw := strings.TrimSpace(query.Get("bank_account_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			h.fail(w, r, fieldProblem("validation_failed", "Provide a valid bank_account_id", "bank_account_id"))
			return
		}
		filters.bankAccountID = &id
	}
	if raw := strings.TrimSpace(query.Get("from")); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "from must be a valid YYYY-MM-DD date", "from"))
			return
		}
		filters.fromDate = &d
	}
	if raw := strings.TrimSpace(query.Get("to")); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "to must be a valid YYYY-MM-DD date", "to"))
			return
		}
		filters.toDate = &d
	}
	if strings.ContainsRune(filters.search, 0) {
		h.fail(w, r, fieldProblem("validation_failed", "Search must be valid text", "q"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListBankTransactions(r.Context(), identity, filters, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetBankTransaction(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createBankTransaction(w http.ResponseWriter, r *http.Request) {
	var input NewBankTransaction
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid bank transaction fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateBankTransaction(r.Context(), identity, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) updateBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input UpdateBankTransactionInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid bank transaction fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateBankTransaction(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteBankTransaction(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) postBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.PostBankTransaction(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) voidBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input VoidBankTransactionInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid void fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.VoidBankTransaction(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) saveImportProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var mapping StatementMapping
	if err := httpapi.DecodeJSON(w, r, &mapping); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide a valid import profile mapping"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.SaveImportProfile(r.Context(), identity, id, mapping)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) importBankStatement(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxStatementBytes+128*1024)
	if err := r.ParseMultipartForm(maxStatementBytes + 64*1024); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide a valid multipart CSV upload (max 5 MB)"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a CSV file", "file"))
		return
	}
	defer func() { _ = file.Close() }()
	rawBytes, err := io.ReadAll(io.LimitReader(file, maxStatementBytes+1))
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Could not read CSV file"))
		return
	}
	var mapping StatementMapping
	rawMapping := strings.TrimSpace(r.FormValue("mapping"))
	if rawMapping == "" {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a column mapping", "mapping"))
		return
	}
	if err := json.Unmarshal([]byte(rawMapping), &mapping); err != nil {
		h.fail(w, r, fieldProblem("validation_failed", "mapping must be valid JSON", "mapping"))
		return
	}
	dryRun := strings.EqualFold(strings.TrimSpace(r.FormValue("dry_run")), "true")
	openingRaw := r.FormValue("opening_balance")
	closingRaw := r.FormValue("closing_balance")
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ImportBankStatement(r.Context(), identity, id, header.Filename, rawBytes, mapping, dryRun, openingRaw, closingRaw)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusCreated
	if dryRun {
		status = http.StatusOK
	}
	httpapi.WriteJSON(w, status, result)
}

func (h *Handler) listBankStatements(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	page, size, err := httpapi.Pagination(r.URL.Query())
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListBankStatements(r.Context(), identity, id, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getBankStatement(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	page, size, err := httpapi.Pagination(r.URL.Query())
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetBankStatement(r.Context(), identity, id, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) updateStatementLineStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide a valid status"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateStatementLineStatus(r.Context(), identity, id, body.Status)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteBankStatement(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteBankStatement(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getReconciliationSetup(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetReconciliationSetup(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) setReconciliationSetup(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input ReconciliationSetupInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid reconciliation setup fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.SetReconciliationSetup(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createOpeningItem(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input NewOpeningItem
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid opening item fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateOpeningItem(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) deleteOpeningItem(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteOpeningItem(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) activateReconciliationSetup(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ActivateReconciliationSetup(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input NewReconciliationInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid reconciliation fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateReconciliation(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) listReconciliations(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	page, size, err := httpapi.Pagination(r.URL.Query())
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ListReconciliations(r.Context(), identity, id, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetReconciliation(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) updateReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input UpdateReconciliationInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid reconciliation fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateReconciliation(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) updateReconciliationItems(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input UpdateReconciliationItemsInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid reconciliation item updates"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UpdateReconciliationItems(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) completeReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CompleteReconciliation(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) deleteReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	if err := h.service.DeleteReconciliation(r.Context(), identity, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) undoReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input UndoReconciliationInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid undo fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.UndoReconciliation(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getMatchSuggestions(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetMatchSuggestions(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) acceptMatchSuggestions(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input AcceptSuggestionsInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid suggestion pairs"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.AcceptMatchSuggestions(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) manualMatchStatementLine(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input ManualMatchInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid match fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.ManualMatchStatementLine(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) createTransactionFromStatementLine(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	var input CreateTransactionFromLineInput
	if err := httpapi.DecodeJSON(w, r, &input); err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid transaction fields"))
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.CreateTransactionFromStatementLine(r.Context(), identity, id, input)
	h.respond(w, r, http.StatusCreated, result, err)
}

func (h *Handler) getBankRegister(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	page, size, err := httpapi.Pagination(q)
	if err != nil {
		h.fail(w, r, problem("validation_failed", "Provide valid pagination parameters"))
		return
	}
	status := strings.TrimSpace(q.Get("status"))
	if status == "" {
		status = "all"
	}
	if status != "all" && status != "cleared" && status != "uncleared" {
		h.fail(w, r, fieldProblem("validation_failed", "status must be all, cleared, or uncleared", "status"))
		return
	}
	var fromDate, toDate *time.Time
	if raw := strings.TrimSpace(q.Get("from")); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "from must be a valid YYYY-MM-DD date", "from"))
			return
		}
		fromDate = &d
	}
	if raw := strings.TrimSpace(q.Get("to")); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "to must be a valid YYYY-MM-DD date", "to"))
			return
		}
		toDate = &d
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetBankRegister(r.Context(), identity, id, fromDate, toDate, status, page, size)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getOutstandingItemsReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rawID := strings.TrimSpace(q.Get("bank_account_id"))
	bankAccountID, err := uuid.Parse(rawID)
	if err != nil || bankAccountID == uuid.Nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid bank_account_id", "bank_account_id"))
		return
	}
	asOf := time.Now().UTC().Truncate(24 * time.Hour)
	if raw := strings.TrimSpace(q.Get("as_of")); raw != "" {
		parsed, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "as_of must be a valid YYYY-MM-DD date", "as_of"))
			return
		}
		asOf = parsed
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetOutstandingItemsReport(r.Context(), identity, bankAccountID, asOf)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getReconciliationReport(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetReconciliationReport(r.Context(), identity, id)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getCashPositionReport(w http.ResponseWriter, r *http.Request) {
	asOf := time.Now().UTC().Truncate(24 * time.Hour)
	if raw := strings.TrimSpace(r.URL.Query().Get("as_of")); raw != "" {
		parsed, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "as_of must be a valid YYYY-MM-DD date", "as_of"))
			return
		}
		asOf = parsed
	}
	identity, _ := auth.IdentityFrom(r.Context())
	result, err := h.service.GetCashPositionReport(r.Context(), identity, asOf)
	h.respond(w, r, http.StatusOK, result, err)
}

func (h *Handler) getReconciliationPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	data, filename, err := h.service.ReconciliationPDF(r.Context(), identity, id)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) getBankTransactionPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())
	data, filename, err := h.service.BankTransactionPDF(r.Context(), identity, id)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) getBankRegisterPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	var fromDate, toDate *time.Time
	if raw := strings.TrimSpace(q.Get("from")); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "from must be a valid YYYY-MM-DD date", "from"))
			return
		}
		fromDate = &d
	}
	if raw := strings.TrimSpace(q.Get("to")); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			h.fail(w, r, fieldProblem("validation_failed", "to must be a valid YYYY-MM-DD date", "to"))
			return
		}
		toDate = &d
	}
	identity, _ := auth.IdentityFrom(r.Context())
	data, filename, err := h.service.BankRegisterPDF(r.Context(), identity, id, fromDate, toDate)
	h.respondPDF(w, r, data, filename, err)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, fieldProblem("validation_failed", "Provide a valid ID", "id"))
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, value any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, value)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var issue Error
	if errors.As(err, &issue) {
		status := http.StatusInternalServerError
		switch issue.Code {
		case "validation_failed":
			status = http.StatusBadRequest
		case "forbidden":
			status = http.StatusForbidden
		case "not_found":
			status = http.StatusNotFound
		case "conflict", "version_conflict", "period_closed", "batch_mode_requires_batch", "managed_by_document", "has_cleared_bank_lines", "before_reconciliation_start", "already_cleared":
			status = http.StatusConflict
		}
		var details []map[string]any
		var detailed detailedError
		if errors.As(err, &detailed) {
			details = detailed.details
		} else if issue.Field != "" {
			details = []map[string]any{{"field": issue.Field, "message": issue.Message}}
		}
		httpapi.WriteErrorDetails(w, r, status, issue.Code, issue.Message, details)
		return
	}
	var access company.Error
	if errors.As(err, &access) {
		httpapi.WriteError(w, r, http.StatusForbidden, string(access), "Company access is unavailable")
		return
	}
	if errors.Is(err, company.ErrForbidden) {
		httpapi.WriteError(w, r, http.StatusForbidden, "forbidden", "Forbidden")
		return
	}
	h.logger.ErrorContext(r.Context(), "banking request failed", "request_id", w.Header().Get("X-Request-ID"), "error", err)
	httpapi.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error")
}
