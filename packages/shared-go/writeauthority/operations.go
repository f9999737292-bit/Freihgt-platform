package writeauthority

import "fmt"

type Operation string

const (
	OpDocumentCreate             Operation = "document.create"
	OpDocumentFileUpload         Operation = "document.file.upload"
	OpDocumentAttachmentCreate   Operation = "document.attachment.create"
	OpDocumentAttachmentFinalize Operation = "document.attachment.finalize"
	OpDocumentReadyForSigning    Operation = "document.ready_for_signing"
	OpDocumentCancel             Operation = "document.cancel"
	OpDocumentArchive            Operation = "document.archive"

	OpPODActionIntent   Operation = "pod.action.intent"
	OpPODActionContent  Operation = "pod.action.content"
	OpPODActionComplete Operation = "pod.action.complete"
)

type ResourceType string

const (
	ResourceParentResource  ResourceType = "parent_resource"
	ResourceDocument        ResourceType = "document"
	ResourceAttachment      ResourceType = "attachment"
	ResourceUploadIntent    ResourceType = "upload_intent"
	ResourceExecutionAction ResourceType = "execution_action"
)

var gatewayOperations = map[Operation]struct{}{
	OpDocumentCreate:             {},
	OpDocumentFileUpload:         {},
	OpDocumentAttachmentCreate:   {},
	OpDocumentAttachmentFinalize: {},
	OpDocumentReadyForSigning:    {},
	OpDocumentCancel:             {},
	OpDocumentArchive:            {},
}

var shipmentOperations = map[Operation]struct{}{
	OpPODActionIntent:   {},
	OpPODActionContent:  {},
	OpPODActionComplete: {},
}

func IsKnownOperation(op Operation) bool {
	_, g := gatewayOperations[op]
	_, s := shipmentOperations[op]
	return g || s
}

func IssuerAllows(issuer string, op Operation) error {
	switch issuer {
	case IssuerGateway:
		if _, ok := gatewayOperations[op]; !ok {
			return fmt.Errorf("%w: issuer %s cannot mint %s", ErrOperationNotAllowed, issuer, op)
		}
	case IssuerShipment:
		if _, ok := shipmentOperations[op]; !ok {
			return fmt.Errorf("%w: issuer %s cannot mint %s", ErrOperationNotAllowed, issuer, op)
		}
	default:
		return fmt.Errorf("%w: unknown issuer %s", ErrUnknownIssuer, issuer)
	}
	return nil
}

func GatewayOperations() []Operation {
	return []Operation{
		OpDocumentCreate,
		OpDocumentFileUpload,
		OpDocumentAttachmentCreate,
		OpDocumentAttachmentFinalize,
		OpDocumentReadyForSigning,
		OpDocumentCancel,
		OpDocumentArchive,
	}
}

func ShipmentOperations() []Operation {
	return []Operation{
		OpPODActionIntent,
		OpPODActionContent,
		OpPODActionComplete,
	}
}
