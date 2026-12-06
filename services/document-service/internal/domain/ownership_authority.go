package domain

import "github.com/freight-platform/shared-go/writeauthority"

// AllowOwnershipState reports whether a server-owned document status may receive
// a read-only ownership proof for one non-create operation. It does not authorize
// the mutation. The write path keeps its own checks.
func AllowOwnershipState(operation string, status string, hasVersion bool) bool {
	switch writeauthority.Operation(operation) {
	case writeauthority.OpDocumentFileUpload, writeauthority.OpDocumentAttachmentCreate, writeauthority.OpDocumentAttachmentFinalize:
		if status == DocumentStatusCancelled || IsSignedEvidenceClass(status) {
			return false
		}
		switch status {
		case DocumentStatusDraft, DocumentStatusRejected, DocumentStatusReadyForSigning, DocumentStatusSigningInProgress:
			return true
		default:
			return false
		}
	case writeauthority.OpDocumentReadyForSigning:
		return status == DocumentStatusDraft && hasVersion
	case writeauthority.OpDocumentCancel:
		return ValidateCancelDocumentStatus(status) == nil && status != DocumentStatusCancelled
	case writeauthority.OpDocumentArchive:
		return ValidateArchiveDocumentStatus(status) == nil
	default:
		return false
	}
}
