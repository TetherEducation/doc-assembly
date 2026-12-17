package document

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/entity/portabledoc"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
	documentuc "github.com/TetherEducation/doc-assembly/core/internal/core/usecase/document"
)

// NewDocumentService creates a new document service.
func NewDocumentService(
	documentRepo port.DocumentRepository,
	recipientRepo port.DocumentRecipientRepository,
	attemptRepo port.SigningAttemptRepository,
	signingUOW port.SigningExecutionUnitOfWork,
	templateRepo port.TemplateRepository,
	versionRepo port.TemplateVersionRepository,
	signerRoleRepo port.TemplateVersionSignerRoleRepository,
	pdfRenderer port.PDFRenderer,
	signingProvider port.SigningProvider,
	storageAdapter port.StorageAdapter,
	eventEmitter *EventEmitter,
	notificationSvc *NotificationService,
	expirationDays int,
	accessTokenRepo port.DocumentAccessTokenRepository,
	fieldResponseRepo port.DocumentFieldResponseRepository,
	storageEnabled bool,
	opts ...DocumentServiceOption,
) *DocumentService {
	svc := &DocumentService{
		documentRepo:      documentRepo,
		recipientRepo:     recipientRepo,
		attemptRepo:       attemptRepo,
		signingUOW:        signingUOW,
		templateRepo:      templateRepo,
		versionRepo:       versionRepo,
		signerRoleRepo:    signerRoleRepo,
		pdfRenderer:       pdfRenderer,
		signingProvider:   signingProvider,
		storageAdapter:    storageAdapter,
		eventEmitter:      eventEmitter,
		notificationSvc:   notificationSvc,
		expirationDays:    expirationDays,
		accessTokenRepo:   accessTokenRepo,
		fieldResponseRepo: fieldResponseRepo,
		storageEnabled:    storageEnabled,
	}
	for _, opt := range opts {
		opt(svc)
	}
	return svc
}

// DocumentServiceOption configures optional DocumentService behaviour.
type DocumentServiceOption func(*DocumentService)

// WithDirectSend enables the opt-in direct-send policy for document creation
// (see DirectSender). Without it, creation always stops in AWAITING_INPUT.
func WithDirectSend(directSender *DirectSender) DocumentServiceOption {
	return func(s *DocumentService) {
		s.directSender = directSender
	}
}

// DocumentService implements document business logic.
type DocumentService struct {
	documentRepo      port.DocumentRepository
	recipientRepo     port.DocumentRecipientRepository
	attemptRepo       port.SigningAttemptRepository
	signingUOW        port.SigningExecutionUnitOfWork
	templateRepo      port.TemplateRepository
	versionRepo       port.TemplateVersionRepository
	signerRoleRepo    port.TemplateVersionSignerRoleRepository
	pdfRenderer       port.PDFRenderer
	signingProvider   port.SigningProvider
	storageAdapter    port.StorageAdapter
	eventEmitter      *EventEmitter
	notificationSvc   *NotificationService
	expirationDays    int
	accessTokenRepo   port.DocumentAccessTokenRepository
	fieldResponseRepo port.DocumentFieldResponseRepository
	storageEnabled    bool
	directSender      *DirectSender
}

// CreateAndSendDocument creates a document and its recipients and places it in
// AWAITING_INPUT. When direct send is enabled (WithDirectSend) and the template has
// no signer-fillable fields, it also starts the signing attempt, in the same
// transaction as the document (see createAndStartSigning).
func (s *DocumentService) CreateAndSendDocument(ctx context.Context, cmd documentuc.CreateDocumentCommand) (*entity.DocumentWithRecipients, error) {
	if err := s.validateOperationType(ctx, cmd); err != nil {
		return nil, err
	}

	version, templateWorkspace, err := s.findTemplateVersion(ctx, cmd.WorkspaceID, cmd.TemplateVersionID)
	if err != nil {
		return nil, err
	}

	if err := s.validateTemplateAndRoles(ctx, cmd, version); err != nil {
		return nil, err
	}

	if templateWorkspace.Workspace != nil && templateWorkspace.Workspace.Type == entity.WorkspaceTypeSystem {
		return nil, entity.ErrInvalidWorkspaceType
	}
	template := templateWorkspace.Template
	if template.DocumentTypeID == nil || *template.DocumentTypeID == "" {
		return nil, entity.ErrDocumentTypeNotFound
	}

	// Opt-in (signing.direct_send): with no signer-fillable fields there is
	// nothing to collect, so the signing attempt starts at creation instead of
	// waiting for a signer to proceed from the public page.
	if s.directSender.appliesToNew(version.ContentStructure) {
		return s.createAndStartSigning(ctx, cmd, *template.DocumentTypeID)
	}

	document, err := s.createDocument(ctx, cmd, *template.DocumentTypeID)
	if err != nil {
		return nil, err
	}

	recipients, err := s.createRecipients(ctx, document.ID, cmd.Recipients)
	if err != nil {
		return nil, err
	}

	// All documents enter AWAITING_INPUT. Tokens are generated on-demand
	// via the email-verification flow (DocumentAccessService).
	if err := s.transitionToAwaitingInput(ctx, document); err != nil {
		return nil, err
	}

	s.notificationSvc.NotifyDocumentCreated(ctx, document.ID)

	return &entity.DocumentWithRecipients{
		Document:   *document,
		Recipients: recipients,
	}, nil
}

// createAndStartSigning is CreateAndSendDocument's direct-send path. The
// document enters AWAITING_INPUT as on the normal path, but it, its recipients
// and its first signing attempt are written in one transaction
// (SigningExecutionUnitOfWork.CreateDocumentAndStartSigning): either all of
// them exist afterwards or none does. A failed start returns an error with
// nothing persisted, so a caller that retries (panel and batch creation carry
// no idempotency key) ends up with one document, not two.
func (s *DocumentService) createAndStartSigning(ctx context.Context, cmd documentuc.CreateDocumentCommand, documentTypeID string) (*entity.DocumentWithRecipients, error) {
	document, err := newDocument(cmd, documentTypeID)
	if err != nil {
		return nil, err
	}

	recipients, err := newRecipients(document.ID, cmd.Recipients)
	if err != nil {
		return nil, err
	}

	if err := document.MarkAsAwaitingInput(); err != nil {
		return nil, fmt.Errorf("marking document as awaiting input: %w", err)
	}

	if _, err := s.directSender.createAndStart(ctx, document, recipients); err != nil {
		return nil, err
	}

	s.emitDocumentCreated(ctx, document.ID)
	document = s.reloadAfterDirectSend(ctx, document)
	s.notificationSvc.NotifyDocumentCreated(ctx, document.ID)

	return &entity.DocumentWithRecipients{
		Document:   *document,
		Recipients: recipients,
	}, nil
}

// findTemplateVersion loads the template version a document is created from,
// with its template and workspace. The version is looked up by ID alone, so one
// whose template belongs to another workspace answers exactly as a missing one
// does, before anything else about it is checked: any other answer (not
// published, its signer-role count, a SYSTEM workspace) would describe another
// workspace's template.
func (s *DocumentService) findTemplateVersion(ctx context.Context, workspaceID, versionID string) (*entity.TemplateVersion, *port.TemplateWorkspace, error) {
	version, err := s.versionRepo.FindByID(ctx, versionID)
	if err != nil {
		return nil, nil, fmt.Errorf("finding template version: %w", err)
	}

	templateWorkspace, err := s.templateRepo.FindTemplateWorkspaceByTemplateID(ctx, version.TemplateID)
	if err != nil {
		return nil, nil, fmt.Errorf("finding template from version: %w", err)
	}
	if templateWorkspace == nil || templateWorkspace.Template == nil {
		return nil, nil, entity.ErrTemplateNotFound
	}
	if templateWorkspace.Template.WorkspaceID != workspaceID {
		return nil, nil, fmt.Errorf("finding template version: %w", entity.ErrVersionNotFound)
	}

	return version, templateWorkspace, nil
}

// validateTemplateAndRoles checks that the version is published and that the
// recipients fill its signer roles, one each.
func (s *DocumentService) validateTemplateAndRoles(ctx context.Context, cmd documentuc.CreateDocumentCommand, version *entity.TemplateVersion) error {
	if !version.IsPublished() {
		return fmt.Errorf("template version is not published")
	}

	signerRoles, err := s.signerRoleRepo.FindByVersionID(ctx, cmd.TemplateVersionID)
	if err != nil {
		return fmt.Errorf("finding signer roles: %w", err)
	}

	if len(cmd.Recipients) != len(signerRoles) {
		return fmt.Errorf("recipient count (%d) does not match signer role count (%d)", len(cmd.Recipients), len(signerRoles))
	}

	roleMap := make(map[string]*entity.TemplateVersionSignerRole)
	for _, role := range signerRoles {
		roleMap[role.ID] = role
	}

	seen := make(map[string]struct{}, len(cmd.Recipients))
	for _, r := range cmd.Recipients {
		if _, ok := roleMap[r.RoleID]; !ok {
			return fmt.Errorf("invalid role ID: %s", r.RoleID)
		}
		// With as many recipients as roles, a repeated role leaves another
		// role unfilled. The database's unique index would reject it with a
		// 500; this is the caller's mistake, so answer 400.
		if _, ok := seen[r.RoleID]; ok {
			return fmt.Errorf("%w: %s", entity.ErrDuplicateRecipientRole, r.RoleID)
		}
		seen[r.RoleID] = struct{}{}
	}

	return nil
}

// validateOperationType validates the operation type and the related document.
// Only RENEW and AMEND may name a related document, and it must belong to the
// caller's workspace (see findRelatedDocument).
func (s *DocumentService) validateOperationType(ctx context.Context, cmd documentuc.CreateDocumentCommand) error {
	opType := cmd.OperationType
	if opType == "" {
		opType = entity.OperationCreate
	}

	if !opType.IsValid() {
		return entity.ErrInvalidOperationType
	}

	if opType != entity.OperationRenew && opType != entity.OperationAmend {
		// These operations have no use for a related document. Stored
		// unchecked, it would link this document to any document, in any
		// workspace, whose ID the caller supplies.
		if cmd.RelatedDocumentID != nil {
			return entity.ErrRelatedDocumentNotAllowed
		}
		return nil
	}

	if cmd.RelatedDocumentID == nil {
		return entity.ErrRelatedDocumentRequired
	}

	relatedDoc, err := s.findRelatedDocument(ctx, cmd.WorkspaceID, *cmd.RelatedDocumentID)
	if err != nil {
		return err
	}

	switch opType {
	case entity.OperationRenew:
		if !relatedDoc.IsCompleted() {
			return entity.ErrDocumentNotCompleted
		}
	case entity.OperationAmend:
		if !relatedDoc.IsTerminal() {
			return entity.ErrDocumentNotTerminal
		}
	}

	return nil
}

// findRelatedDocument loads the document a RENEW or AMEND names. Document
// lookups select by ID alone, so a document in another workspace answers
// ErrRelatedDocumentNotFound, the same as a missing document or an ID that is
// not a UUID: any other answer would confirm that the ID exists elsewhere.
func (s *DocumentService) findRelatedDocument(ctx context.Context, workspaceID, documentID string) (*entity.Document, error) {
	if _, err := uuid.Parse(documentID); err != nil {
		return nil, entity.ErrRelatedDocumentNotFound
	}

	doc, err := s.documentRepo.FindByID(ctx, documentID)
	if errors.Is(err, entity.ErrDocumentNotFound) {
		return nil, entity.ErrRelatedDocumentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("finding related document: %w", err)
	}
	if doc.WorkspaceID != workspaceID {
		return nil, entity.ErrRelatedDocumentNotFound
	}

	return doc, nil
}

// createDocument creates and persists the document entity.
func (s *DocumentService) createDocument(ctx context.Context, cmd documentuc.CreateDocumentCommand, documentTypeID string) (*entity.Document, error) {
	document, err := newDocument(cmd, documentTypeID)
	if err != nil {
		return nil, err
	}

	docID, err := s.documentRepo.Create(ctx, document)
	if err != nil {
		return nil, fmt.Errorf("creating document: %w", err)
	}
	document.ID = docID

	return document, nil
}

// newDocument builds and validates a new document from the command without persisting it.
func newDocument(cmd documentuc.CreateDocumentCommand, documentTypeID string) (*entity.Document, error) {
	document := entity.NewDocument(cmd.WorkspaceID, cmd.TemplateVersionID)
	document.DocumentTypeID = documentTypeID
	document.ID = uuid.NewString()
	document.SetTitle(cmd.Title)

	if cmd.OperationType != "" && cmd.OperationType != entity.OperationCreate {
		document.SetOperationType(cmd.OperationType)
	}

	if cmd.RelatedDocumentID != nil {
		document.SetRelatedDocumentID(*cmd.RelatedDocumentID)
	}

	if cmd.ClientExternalReferenceID != nil {
		document.SetExternalReference(*cmd.ClientExternalReferenceID)
	}
	// Ensure transactional_id is always present for traceability and DB constraints.
	document.SetTransactionalID(uuid.NewString())

	if cmd.InjectedValues != nil {
		valuesJSON, err := json.Marshal(cmd.InjectedValues)
		if err != nil {
			return nil, fmt.Errorf("marshaling injected values: %w", err)
		}
		document.SetInjectedValues(valuesJSON)
	}

	if err := document.Validate(); err != nil {
		return nil, fmt.Errorf("validating document: %w", err)
	}

	return document, nil
}

// createRecipients creates and persists the document recipients.
func (s *DocumentService) createRecipients(ctx context.Context, docID string, cmdRecipients []documentuc.DocumentRecipientCommand) ([]*entity.DocumentRecipient, error) {
	recipients, err := newRecipients(docID, cmdRecipients)
	if err != nil {
		return nil, err
	}

	if err := s.recipientRepo.CreateBatch(ctx, recipients); err != nil {
		return nil, fmt.Errorf("creating recipients: %w", err)
	}

	return recipients, nil
}

// newRecipients builds and validates the document recipients without persisting them.
func newRecipients(docID string, cmdRecipients []documentuc.DocumentRecipientCommand) ([]*entity.DocumentRecipient, error) {
	recipients := make([]*entity.DocumentRecipient, len(cmdRecipients))

	for i, r := range cmdRecipients {
		recipient := entity.NewDocumentRecipient(docID, r.RoleID, r.Name, r.Email)
		recipient.ID = uuid.NewString()

		if err := recipient.Validate(); err != nil {
			return nil, fmt.Errorf("validating recipient: %w", err)
		}

		recipients[i] = recipient
	}

	return recipients, nil
}

// GetDocument retrieves a document by ID.
func (s *DocumentService) GetDocument(ctx context.Context, id string) (*entity.Document, error) {
	return s.documentRepo.FindByID(ctx, id)
}

// GetDocumentWithRecipients retrieves a document with all its recipients.
func (s *DocumentService) GetDocumentWithRecipients(ctx context.Context, id string) (*entity.DocumentWithRecipients, error) {
	return s.documentRepo.FindByIDWithRecipients(ctx, id)
}

// ListDocuments lists documents in a workspace with optional filters.
func (s *DocumentService) ListDocuments(ctx context.Context, workspaceID string, filters port.DocumentFilters) ([]*entity.DocumentListItem, error) {
	return s.documentRepo.FindByWorkspace(ctx, workspaceID, filters)
}

// ListDocumentTypeFilterOptions lists distinct document types on workspace documents.
func (s *DocumentService) ListDocumentTypeFilterOptions(ctx context.Context, workspaceID string) ([]*entity.DocumentTypeFilterOption, error) {
	return s.documentRepo.ListDistinctDocumentTypesForWorkspace(ctx, workspaceID)
}

// GetSigningURL returns a recipient's own provider signing link (for Documenso,
// {signing_base_url}/sign/{token}), as stored on the active attempt when the
// provider accepted the envelope. Staff hand it to the signer directly, so it is
// the plain link, not the embed URL meant for an iframe, and reading it costs no
// provider call. Whoever holds the link can sign as that recipient, so the route
// requires OPERATOR.
func (s *DocumentService) GetSigningURL(ctx context.Context, documentID, recipientID string) (string, error) {
	doc, err := s.documentRepo.FindByIDWithRecipients(ctx, documentID)
	if err != nil {
		return "", fmt.Errorf("finding document: %w", err)
	}
	if !hasRecipient(doc.Recipients, recipientID) {
		return "", entity.ErrDocumentRecipientNotFound
	}
	if doc.ActiveAttemptID == nil || *doc.ActiveAttemptID == "" {
		return "", entity.ErrSigningAttemptNotFound
	}
	attemptRecipients, err := s.attemptRepo.FindRecipientsByAttemptID(ctx, *doc.ActiveAttemptID)
	if err != nil {
		return "", fmt.Errorf("finding attempt recipients: %w", err)
	}
	for _, r := range attemptRecipients {
		if r.DocumentRecipientID == nil || *r.DocumentRecipientID != recipientID {
			continue
		}
		if r.SigningURL == nil || strings.TrimSpace(*r.SigningURL) == "" {
			return "", entity.ErrSigningURLNotReady
		}
		return *r.SigningURL, nil
	}
	// The recipient is on the document but not yet on its active attempt.
	return "", entity.ErrSigningURLNotReady
}

func hasRecipient(recipients []*entity.DocumentRecipient, recipientID string) bool {
	for _, r := range recipients {
		if r != nil && r.ID == recipientID {
			return true
		}
	}
	return false
}

// RefreshDocumentStatus requests an attempt-scoped River refresh and returns the current projection.
func (s *DocumentService) RefreshDocumentStatus(ctx context.Context, documentID string) (*entity.DocumentWithRecipients, error) {
	doc, err := s.documentRepo.FindByID(ctx, documentID)
	if err != nil {
		return nil, fmt.Errorf("finding document: %w", err)
	}
	if doc.ActiveAttemptID == nil || *doc.ActiveAttemptID == "" {
		return s.documentRepo.FindByIDWithRecipients(ctx, documentID)
	}
	attempt, err := s.attemptRepo.FindByID(ctx, *doc.ActiveAttemptID)
	if err != nil {
		return nil, fmt.Errorf("finding active signing attempt: %w", err)
	}
	if attempt.ProviderDocumentID == nil || attempt.IsTerminal() {
		return s.documentRepo.FindByIDWithRecipients(ctx, documentID)
	}
	if err := s.signingUOW.TransitionAndEnqueue(ctx, attempt, port.SigningJobPhaseRefreshProviderStatus, "ATTEMPT_REFRESH_REQUESTED"); err != nil {
		return nil, fmt.Errorf("enqueueing attempt refresh: %w", err)
	}
	return s.documentRepo.FindByIDWithRecipients(ctx, documentID)
}

// defaultCancellationReason is what the panel has always written, and is kept as
// the fallback so panel-initiated cancellations read exactly as they did before.
const defaultCancellationReason = "cancelled by user"

// resolveCancellationReason picks the reason to persist against a cancellation.
//
// A caller that supplies only whitespace has effectively supplied nothing, and
// storing "   " would be worse than the default: it reads as a recorded reason
// while carrying none.
func resolveCancellationReason(reason *string) string {
	if reason == nil {
		return defaultCancellationReason
	}
	if trimmed := strings.TrimSpace(*reason); trimmed != "" {
		return trimmed
	}
	return defaultCancellationReason
}

// CancelDocument cancels/voids a document that is pending signatures.
func (s *DocumentService) CancelDocument(ctx context.Context, documentID string) error {
	return s.CancelDocumentWithReason(ctx, documentID, nil)
}

// CancelDocumentWithReason cancels a pending document and records why.
//
// The reason is not decoration. Every envelope voided by hand during the August
// 2026 cleanup had to have its justification reconstructed afterwards from
// admission records, because "cancelled by user" is what the panel writes for
// every cancellation regardless of cause. A service-to-service caller knows the
// actual reason ("admission cancelled by campus"), and storing it is the
// difference between an audit trail and a guess.
//
//nolint:nestif
func (s *DocumentService) CancelDocumentWithReason(ctx context.Context, documentID string, reason *string) error {
	doc, err := s.documentRepo.FindByID(ctx, documentID)
	if err != nil {
		return fmt.Errorf("finding document: %w", err)
	}

	oldStatus := string(doc.Status)

	// A completed document is terminal, so a signed contract can never be voided
	// through this path - the legal record is immutable by construction, not by
	// the caller remembering to check.
	if doc.IsTerminal() {
		return fmt.Errorf("cannot cancel document in terminal state: %s", doc.Status)
	}

	invalidationReason := resolveCancellationReason(reason)

	if doc.ActiveAttemptID != nil && *doc.ActiveAttemptID != "" {
		attempt, err := s.attemptRepo.FindByID(ctx, *doc.ActiveAttemptID)
		if err != nil {
			return fmt.Errorf("finding active attempt: %w", err)
		}
		if err := s.signingUOW.TerminateActiveAttempt(ctx, attempt, entity.SigningAttemptStatusCancelled, invalidationReason, "ATTEMPT_CANCELLED"); err != nil {
			return fmt.Errorf("cancelling active attempt: %w", err)
		}
	} else {
		if err := doc.MarkAsVoided(); err != nil {
			return fmt.Errorf("marking document as cancelled: %w", err)
		}
		if err := s.documentRepo.Update(ctx, doc); err != nil {
			return fmt.Errorf("updating document: %w", err)
		}
	}

	cancelMetadata, _ := json.Marshal(map[string]any{"reason": invalidationReason})
	s.eventEmitter.EmitDocumentEvent(ctx, documentID, entity.EventDocumentCancelled, entity.ActorUser, "", oldStatus, string(entity.DocumentStatusCancelled), cancelMetadata)

	slog.InfoContext(ctx, "document cancelled",
		slog.String("document_id", documentID),
		slog.String("reason", invalidationReason),
	)

	return nil
}

// DeprecateDocument invalidates a completed document and performs best-effort provider cleanup.
func (s *DocumentService) DeprecateDocument(ctx context.Context, documentID string, reason *string) (*documentuc.DeprecateDocumentResult, error) {
	doc, err := s.documentRepo.FindByID(ctx, documentID)
	if err != nil {
		return nil, fmt.Errorf("finding document: %w", err)
	}
	if doc.Status != entity.DocumentStatusCompleted {
		return nil, entity.ErrInvalidDocumentState
	}

	oldStatus := string(doc.Status)
	cleanup := s.cleanupProviderForDeprecatedDocument(ctx, doc)

	if err := doc.UpdateStatus(entity.DocumentStatusInvalidated); err != nil {
		return nil, fmt.Errorf("marking document deprecated: %w", err)
	}
	doc.IsActive = false
	now := time.Now().UTC()
	doc.SupersededAt = &now
	doc.SupersedeReason = reason
	if err := s.documentRepo.Update(ctx, doc); err != nil {
		return nil, fmt.Errorf("updating deprecated document: %w", err)
	}

	metadata, _ := json.Marshal(map[string]any{
		"reason":           reasonString(reason),
		"providerCleanup":  cleanup,
		"deprecationState": string(entity.DocumentStatusInvalidated),
	})
	s.eventEmitter.EmitDocumentEvent(ctx, documentID, entity.EventDocumentDeprecated, entity.ActorUser, "", oldStatus, string(entity.DocumentStatusInvalidated), metadata)

	return &documentuc.DeprecateDocumentResult{Document: doc, ProviderCleanup: cleanup}, nil
}

func (s *DocumentService) cleanupProviderForDeprecatedDocument(ctx context.Context, doc *entity.Document) *documentuc.ProviderCleanupResult {
	if doc.ActiveAttemptID == nil || *doc.ActiveAttemptID == "" {
		return nil
	}
	attempt, err := s.attemptRepo.FindByID(ctx, *doc.ActiveAttemptID)
	if err != nil || attempt.ProviderDocumentID == nil || *attempt.ProviderDocumentID == "" {
		return nil
	}

	status := "UNSUPPORTED"
	result := &documentuc.ProviderCleanupResult{Status: status, Reason: "provider cleanup is not supported"}
	if s.signingProvider != nil && s.signingProvider.ProviderCapabilities().CanCancel {
		providerResult, cleanupErr := s.signingProvider.CleanupProviderDocument(ctx, &port.CleanupProviderDocumentRequest{
			ProviderDocumentID: *attempt.ProviderDocumentID,
			Environment:        entity.EnvironmentProd,
		})
		if cleanupErr != nil {
			status = "FAILED_RETRYABLE"
			result = &documentuc.ProviderCleanupResult{Status: status, Reason: cleanupErr.Error()}
		} else {
			status = providerResult.Status
			result = &documentuc.ProviderCleanupResult{
				Action: providerResult.Action,
				Status: providerResult.Status,
				Reason: providerResult.Reason,
			}
		}
	}

	attempt.CleanupStatus = &status
	if result.Action != "" {
		attempt.CleanupAction = &result.Action
	}
	if result.Reason != "" && status != "SUCCEEDED" {
		attempt.CleanupError = &result.Reason
	}
	if err := s.attemptRepo.Update(ctx, attempt); err != nil {
		slog.WarnContext(ctx, "failed to persist deprecated document provider cleanup",
			"document_id", doc.ID,
			"attempt_id", attempt.ID,
			"error", err,
		)
	}
	return result
}

func reasonString(reason *string) string {
	if reason == nil {
		return ""
	}
	return *reason
}

// HandleWebhookEvent processes an incoming webhook event from the signing provider.
//
// The attempt loaded here only identifies the row. Its state is merged under lock
// by ApplyProviderWebhook, because the worker can advance the provider submission
// between this read and the write (Documenso sends DOCUMENT_CREATED while the
// worker is still adding recipients and fields).
func (s *DocumentService) HandleWebhookEvent(ctx context.Context, event *port.WebhookEvent) error {
	attempt, err := s.findAttemptForWebhook(ctx, event)
	if err != nil {
		return fmt.Errorf("finding signing attempt for webhook: %w", err)
	}

	slog.InfoContext(ctx, "processing attempt webhook event",
		slog.String("event_type", event.EventType),
		slog.String("document_id", attempt.DocumentID),
		slog.String("attempt_id", attempt.ID),
		slog.String("provider_document_id", event.ProviderDocumentID),
	)

	providerSignedAt := webhookSignedTimes(event)
	var sends map[string]*entity.RecipientSend
	if s.eventEmitter.TimelineEnabled() {
		for _, r := range event.Recipients {
			if r.Send != nil && r.ProviderRecipientID != "" {
				if sends == nil {
					sends = make(map[string]*entity.RecipientSend)
				}
				sends[r.ProviderRecipientID] = r.Send
			}
		}
	}
	if len(providerSignedAt) > 0 || len(sends) > 0 {
		if err := s.recordProviderEvents(ctx, attempt, providerSignedAt, sends); err != nil {
			slog.WarnContext(ctx, "failed to record recipient events from webhook", slog.String("error", err.Error()))
		}
	}
	if event.ProviderRecipientID != "" && event.RecipientStatus != nil {
		if err := s.updateAttemptRecipientFromWebhook(ctx, attempt, event.ProviderRecipientID, *event.RecipientStatus, providerSignedAt); err != nil {
			slog.WarnContext(ctx, "failed to update attempt recipient from webhook", slog.String("error", err.Error()))
		}
	}
	if event.DocumentStatus != nil && *event.DocumentStatus == entity.SigningAttemptStatusCompleted {
		if err := s.markAttemptRecipientsSigned(ctx, attempt, providerSignedAt); err != nil {
			return fmt.Errorf("marking completed attempt recipients signed: %w", err)
		}
	}

	result, err := s.signingUOW.ApplyProviderWebhook(ctx, attempt.ID, entity.ProviderReport{
		Status:         event.DocumentStatus,
		CorrelationKey: event.ProviderCorrelationKey,
		DocumentID:     event.ProviderDocumentID,
	})
	if err != nil {
		return fmt.Errorf("persisting webhook onto signing attempt: %w", err)
	}
	if event.DocumentStatus != nil && !result.StatusChanged && *event.DocumentStatus != result.NewStatus {
		slog.InfoContext(ctx, "webhook status left to the signing worker",
			slog.String("event_type", event.EventType),
			slog.String("attempt_id", attempt.ID),
			slog.String("reported_status", string(*event.DocumentStatus)),
			slog.String("attempt_status", string(result.NewStatus)),
		)
	}
	_ = s.attemptRepo.InsertEvent(ctx, &entity.SigningAttemptEvent{AttemptID: attempt.ID, DocumentID: attempt.DocumentID, EventType: "ATTEMPT_WEBHOOK_RECEIVED", OldStatus: &result.OldStatus, NewStatus: &result.NewStatus, ProviderName: &event.ProviderName, ProviderDocumentID: &event.ProviderDocumentID, CorrelationKey: &event.ProviderCorrelationKey, RawPayload: event.RawPayload})
	return nil
}

func (s *DocumentService) findAttemptForWebhook(ctx context.Context, event *port.WebhookEvent) (*entity.SigningAttempt, error) {
	if event.ProviderDocumentID != "" {
		attempt, err := s.attemptRepo.FindByProviderDocumentID(ctx, event.ProviderName, event.ProviderDocumentID)
		if err == nil {
			return attempt, nil
		}
		if !errors.Is(err, entity.ErrRecordNotFound) || event.ProviderCorrelationKey == "" {
			return nil, err
		}
	}
	if event.ProviderCorrelationKey != "" {
		return s.attemptRepo.FindByProviderCorrelationKey(ctx, event.ProviderName, event.ProviderCorrelationKey)
	}
	return nil, entity.ErrRecordNotFound
}

// webhookSignedTimes maps each recipient the provider reports as signed, with
// its own signing time, by provider recipient ID.
func webhookSignedTimes(event *port.WebhookEvent) map[string]time.Time {
	times := make(map[string]time.Time, len(event.Recipients))
	for _, r := range event.Recipients {
		if r.Signed && r.SignedAt != nil && r.ProviderRecipientID != "" {
			times[r.ProviderRecipientID] = r.SignedAt.UTC()
		}
	}
	return times
}

// recordProviderEvents records confirmed sends and marks recipients reported as
// signed, on the attempt and on the document recipient the panel shows, at
// the provider's time for that signer. Each signer's time is recorded as soon
// as a webhook reports it, not only at completion, and a later signer's
// webhook can't stamp an earlier signer with its own time.
func (s *DocumentService) recordProviderEvents(ctx context.Context, attempt *entity.SigningAttempt, signedAt map[string]time.Time, sends map[string]*entity.RecipientSend) error {
	recipients, err := s.attemptRepo.FindRecipientsByAttemptID(ctx, attempt.ID)
	if err != nil {
		return err
	}
	for _, recipient := range recipients {
		if recipient.ProviderRecipientID == nil {
			continue
		}
		if send := sends[*recipient.ProviderRecipientID]; send != nil {
			s.eventEmitter.EmitTimelineEvent(ctx, send.TimelineEvent(attempt.DocumentID, recipient, entity.ActorWebhook, time.Now().UTC()))
		}
		at, ok := signedAt[*recipient.ProviderRecipientID]
		if !ok {
			continue
		}
		if err := s.markAttemptRecipientSigned(ctx, attempt.DocumentID, recipient, at, true); err != nil {
			return err
		}
	}
	return nil
}

func (s *DocumentService) updateAttemptRecipientFromWebhook(
	ctx context.Context,
	attempt *entity.SigningAttempt,
	providerRecipientID string,
	status entity.RecipientStatus,
	providerSignedAt map[string]time.Time,
) error {
	recipients, err := s.attemptRepo.FindRecipientsByAttemptID(ctx, attempt.ID)
	if err != nil {
		return err
	}
	for _, recipient := range recipients {
		if recipient.ProviderRecipientID == nil || *recipient.ProviderRecipientID != providerRecipientID {
			continue
		}
		if status.Normalize() == entity.RecipientStatusSigned {
			// Without the provider's time, fall back to now.
			at, fromProvider := providerSignedAt[providerRecipientID]
			if !fromProvider {
				at = time.Now().UTC()
			}
			return s.markAttemptRecipientSigned(ctx, attempt.DocumentID, recipient, at, fromProvider)
		}
		oldStatus := recipient.Status
		recipient.Status = status.Normalize()
		if err := s.attemptRepo.UpdateRecipient(ctx, recipient); err != nil {
			return err
		}
		if eventType := entity.TimelineEventForRecipientStatus(oldStatus, recipient.Status); eventType != "" {
			s.eventEmitter.EmitTimelineEvent(ctx, entity.NewRecipientTimelineEvent(
				attempt.DocumentID, recipient, eventType, entity.ActorWebhook, oldStatus,
				time.Now().UTC(), entity.TimelineTimeEngine,
			))
		}
		return nil
	}
	return entity.ErrRecordNotFound
}

// markAttemptRecipientsSigned marks every recipient of a completed attempt as
// signed. Times the provider gave win; a recipient already signed keeps its
// time; only a recipient with neither gets the completion time.
func (s *DocumentService) markAttemptRecipientsSigned(ctx context.Context, attempt *entity.SigningAttempt, providerSignedAt map[string]time.Time) error {
	recipients, err := s.attemptRepo.FindRecipientsByAttemptID(ctx, attempt.ID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, recipient := range recipients {
		at, fromProvider := now, false
		if recipient.ProviderRecipientID != nil {
			if t, ok := providerSignedAt[*recipient.ProviderRecipientID]; ok {
				at, fromProvider = t, true
			}
		}
		if !fromProvider && recipient.SignedAt != nil {
			at = *recipient.SignedAt
		}
		if err := s.markAttemptRecipientSigned(ctx, attempt.DocumentID, recipient, at, fromProvider); err != nil {
			return err
		}
	}
	return nil
}

// markAttemptRecipientSigned marks an attempt recipient and its document
// recipient as signed at signedAt. A recipient already signed keeps its time
// unless fromProvider: the provider's time replaces a time the engine guessed
// (the moment a webhook arrived) before the provider's was known. With the
// signing timeline on, the change is recorded as RECIPIENT_SIGNED at that time.
func (s *DocumentService) markAttemptRecipientSigned(ctx context.Context, documentID string, recipient *entity.SigningAttemptRecipient, signedAt time.Time, fromProvider bool) error {
	oldStatus := recipient.Status
	alreadySigned := recipient.Status == entity.RecipientStatusSigned
	timeChanges := recipient.SignedAt == nil || !recipient.SignedAt.Equal(signedAt)
	if !alreadySigned || (fromProvider && timeChanges) {
		recipient.Status = entity.RecipientStatusSigned
		at := signedAt
		recipient.SignedAt = &at
		if err := s.attemptRepo.UpdateRecipient(ctx, recipient); err != nil {
			return err
		}
		timeSource := entity.TimelineTimeEngine
		if fromProvider {
			timeSource = entity.TimelineTimeProvider
		}
		s.eventEmitter.EmitTimelineEvent(ctx, entity.NewRecipientTimelineEvent(
			documentID, recipient, entity.EventRecipientSigned, entity.ActorWebhook, oldStatus,
			at, timeSource,
		))
	}
	if recipient.DocumentRecipientID == nil {
		return nil
	}
	docAt := signedAt
	if recipient.SignedAt != nil {
		docAt = *recipient.SignedAt
	}
	return s.markDocumentRecipientSigned(ctx, *recipient.DocumentRecipientID, docAt, fromProvider)
}

func (s *DocumentService) markDocumentRecipientSigned(ctx context.Context, recipientID string, signedAt time.Time, fromProvider bool) error {
	recipient, err := s.recipientRepo.FindByID(ctx, recipientID)
	if err != nil {
		return err
	}
	if recipient.Status == entity.RecipientStatusSigned {
		if !fromProvider || (recipient.SignedAt != nil && recipient.SignedAt.Equal(signedAt)) {
			return nil
		}
		at := signedAt.UTC()
		recipient.SignedAt = &at
		return s.recipientRepo.Update(ctx, recipient)
	}
	if err := recipient.MarkAsSignedAt(signedAt); err != nil {
		return err
	}
	return s.recipientRepo.Update(ctx, recipient)
}

// GetDocumentsByExternalRef finds documents by the client's external reference ID.
func (s *DocumentService) GetDocumentsByExternalRef(ctx context.Context, workspaceID, externalRef string) ([]*entity.Document, error) {
	return s.documentRepo.FindByClientExternalRef(ctx, workspaceID, externalRef)
}

// GetDocumentRecipients retrieves all recipients for a document with their role information.
func (s *DocumentService) GetDocumentRecipients(ctx context.Context, documentID string) ([]*entity.DocumentRecipientWithRole, error) {
	if _, err := s.documentRepo.FindByID(ctx, documentID); err != nil {
		return nil, err
	}
	return s.recipientRepo.FindByDocumentIDWithRoles(ctx, documentID)
}

// GetDocumentStatistics returns document statistics for a workspace.
func (s *DocumentService) GetDocumentStatistics(ctx context.Context, workspaceID string) (*documentuc.DocumentStatistics, error) {
	total, err := s.documentRepo.CountByWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("counting documents: %w", err)
	}

	pending, err := s.documentRepo.CountByStatus(ctx, workspaceID, entity.DocumentStatusReadyToSign)
	if err != nil {
		return nil, fmt.Errorf("counting pending documents: %w", err)
	}

	inProgress, err := s.documentRepo.CountByStatus(ctx, workspaceID, entity.DocumentStatusSigning)
	if err != nil {
		return nil, fmt.Errorf("counting in-progress documents: %w", err)
	}

	completed, err := s.documentRepo.CountByStatus(ctx, workspaceID, entity.DocumentStatusCompleted)
	if err != nil {
		return nil, fmt.Errorf("counting completed documents: %w", err)
	}

	declined, err := s.documentRepo.CountByStatus(ctx, workspaceID, entity.DocumentStatusDeclined)
	if err != nil {
		return nil, fmt.Errorf("counting declined documents: %w", err)
	}

	return &documentuc.DocumentStatistics{
		Total:      total,
		Pending:    pending,
		InProgress: inProgress,
		Completed:  completed,
		Declined:   declined,
		ByStatus: map[string]int{
			entity.DocumentStatusReadyToSign.String(): pending,
			entity.DocumentStatusSigning.String():     inProgress,
			entity.DocumentStatusCompleted.String():   completed,
			entity.DocumentStatusDeclined.String():    declined,
		},
	}, nil
}

// GetDocumentPDF returns the signed PDF for a completed document. A document
// that was never completed answers ErrInvalidDocumentState (409) before any
// storage or provider call. INVALIDATED is allowed because deprecating a
// completed document invalidates it, and its signed PDF stays downloadable.
func (s *DocumentService) GetDocumentPDF(ctx context.Context, documentID string) ([]byte, string, error) {
	doc, err := s.documentRepo.FindByID(ctx, documentID)
	if err != nil {
		return nil, "", fmt.Errorf("finding document: %w", err)
	}
	if doc.Status != entity.DocumentStatusCompleted && doc.Status != entity.DocumentStatusInvalidated {
		return nil, "", fmt.Errorf("document is %s, not completed: %w", doc.Status, entity.ErrInvalidDocumentState)
	}
	if !s.storageEnabled {
		return nil, "", fmt.Errorf("signed PDF storage is disabled")
	}

	storageKey := completedPDFStorageKey(doc.CompletedPDFURL)
	var completedAttempt *entity.SigningAttempt
	if storageKey == "" && doc.ActiveAttemptID != nil && *doc.ActiveAttemptID != "" {
		attempt, err := s.attemptRepo.FindByID(ctx, *doc.ActiveAttemptID)
		if err != nil {
			return nil, "", fmt.Errorf("finding active completed attempt: %w", err)
		}
		completedAttempt = attempt
		storageKey = completedPDFStorageKey(stringValueFromJSON(attempt.ProviderUploadPayload, "completedPdfUrl"))
	}
	if storageKey == "" {
		if completedAttempt == nil {
			return nil, "", entity.ErrSignedPDFNotAvailable
		}
		result, err := s.downloadProviderCompletedPDF(ctx, completedAttempt)
		if err != nil {
			return nil, "", err
		}
		return result.PDF, providerCompletedPDFFilename(result.Filename, doc), nil
	}

	data, err := s.storageAdapter.Download(ctx, &port.StorageRequest{Key: storageKey})
	if err != nil {
		return nil, "", fmt.Errorf("downloading PDF from storage: %w", err)
	}

	return data, signedDocumentFilename(doc), nil
}

func (s *DocumentService) downloadProviderCompletedPDF(ctx context.Context, attempt *entity.SigningAttempt) (*port.DownloadCompletedPDFResult, error) {
	if s.signingProvider == nil || !s.signingProvider.ProviderCapabilities().CanDownloadCompletedPDF {
		return nil, entity.ErrSignedPDFNotAvailable
	}
	if attempt.ProviderDocumentID == nil || *attempt.ProviderDocumentID == "" {
		return nil, entity.ErrSignedPDFNotAvailable
	}
	result, err := s.signingProvider.DownloadCompletedPDF(ctx, &port.DownloadCompletedPDFRequest{
		ProviderDocumentID: *attempt.ProviderDocumentID,
		Environment:        entity.EnvironmentProd,
	})
	if err != nil {
		return nil, fmt.Errorf("downloading completed PDF from provider: %w", err)
	}
	if len(result.PDF) == 0 {
		return nil, entity.ErrSignedPDFNotAvailable
	}
	return result, nil
}

// ExpireDocuments finds and expires documents that have passed their expiration time.
func (s *DocumentService) ExpireDocuments(ctx context.Context, limit int) error {
	docs, err := s.documentRepo.FindExpired(ctx, limit)
	if err != nil {
		return fmt.Errorf("finding expired documents: %w", err)
	}

	for _, doc := range docs {
		s.expireSingleDocument(ctx, doc)
	}

	if len(docs) > 0 {
		slog.InfoContext(ctx, "expired documents processed", slog.Int("count", len(docs)))
	}

	return nil
}

// expireSingleDocument expires a single document and cancels it with the provider.
func (s *DocumentService) expireSingleDocument(ctx context.Context, doc *entity.Document) {
	oldStatus := string(doc.Status)

	if doc.ActiveAttemptID != nil && *doc.ActiveAttemptID != "" {
		attempt, err := s.attemptRepo.FindByID(ctx, *doc.ActiveAttemptID)
		if err != nil {
			slog.WarnContext(ctx, "failed to load expired document attempt",
				slog.String("document_id", doc.ID),
				slog.String("error", err.Error()),
			)
			return
		}
		if err := s.signingUOW.TerminateActiveAttempt(ctx, attempt, entity.SigningAttemptStatusInvalidated, "document expired", "ATTEMPT_EXPIRED"); err != nil {
			slog.WarnContext(ctx, "failed to invalidate expired attempt",
				slog.String("document_id", doc.ID),
				slog.String("attempt_id", attempt.ID),
				slog.String("error", err.Error()),
			)
			return
		}
	} else if err := doc.MarkAsExpired(); err != nil {
		slog.WarnContext(ctx, "failed to mark document as expired",
			slog.String("document_id", doc.ID),
			slog.String("error", err.Error()),
		)
		return
	}

	if err := s.documentRepo.Update(ctx, doc); err != nil {
		slog.WarnContext(ctx, "failed to update expired document",
			slog.String("document_id", doc.ID),
			slog.String("error", err.Error()),
		)
		return
	}

	s.eventEmitter.EmitDocumentEvent(ctx, doc.ID, entity.EventDocumentExpired, entity.ActorSystem, "", oldStatus, string(entity.DocumentStatusInvalidated), nil)

	slog.InfoContext(ctx, "document expired",
		slog.String("document_id", doc.ID),
		slog.String("previous_status", oldStatus),
	)
}

// CreateDocumentsBatch creates multiple documents in a single batch.
func (s *DocumentService) CreateDocumentsBatch(ctx context.Context, cmds []documentuc.CreateDocumentCommand) ([]documentuc.BatchDocumentResult, error) {
	results := make([]documentuc.BatchDocumentResult, len(cmds))

	for i, cmd := range cmds {
		doc, err := s.CreateAndSendDocument(ctx, cmd)
		results[i] = documentuc.BatchDocumentResult{
			Index:    i,
			Document: doc,
			Error:    err,
		}
	}

	return results, nil
}

// SendReminder sends reminder notifications to pending recipients of a document.
func (s *DocumentService) SendReminder(ctx context.Context, documentID string) error {
	return s.notificationSvc.SendReminder(ctx, documentID)
}

// parsePortableDocument is a helper to parse document content.
func parsePortableDocument(content json.RawMessage) (*portabledoc.Document, error) {
	return portabledoc.Parse(content)
}

// transitionToAwaitingInput marks the document as AWAITING_INPUT.
// Tokens are now generated on-demand via the email-verification flow (DocumentAccessService).
func (s *DocumentService) transitionToAwaitingInput(
	ctx context.Context,
	document *entity.Document,
) error {
	if err := document.MarkAsAwaitingInput(); err != nil {
		return fmt.Errorf("marking document as awaiting input: %w", err)
	}

	if err := s.documentRepo.Update(ctx, document); err != nil {
		return fmt.Errorf("updating document to awaiting input: %w", err)
	}

	s.emitDocumentCreated(ctx, document.ID)

	slog.InfoContext(ctx, "document awaiting input",
		slog.String("document_id", document.ID),
	)

	return nil
}

// emitDocumentCreated records the DOCUMENT_CREATED event both creation paths write.
func (s *DocumentService) emitDocumentCreated(ctx context.Context, documentID string) {
	s.eventEmitter.EmitDocumentEvent(ctx, documentID, entity.EventDocumentCreated, entity.ActorUser, "", "", string(entity.DocumentStatusDraft), nil)
}

// reloadAfterDirectSend re-reads the document so callers see the attempt
// projection (status, active attempt) written by the signing unit of work.
// The attempt is already committed, so a failed re-read only logs and returns
// the in-memory copy rather than failing the request.
func (s *DocumentService) reloadAfterDirectSend(ctx context.Context, document *entity.Document) *entity.Document {
	reloaded, err := s.documentRepo.FindByID(ctx, document.ID)
	if err != nil {
		slog.WarnContext(ctx, "direct send: reloading document after attempt creation failed",
			slog.String("document_id", document.ID),
			slog.String("error", err.Error()),
		)
		return document
	}
	return reloaded
}

// generateAccessToken creates a cryptographically random hex-encoded token (128 chars).
func generateAccessToken() (string, error) {
	b := make([]byte, 64)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating random bytes: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Verify DocumentService implements DocumentUseCase
var _ documentuc.DocumentUseCase = (*DocumentService)(nil)
