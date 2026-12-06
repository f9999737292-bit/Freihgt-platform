package domain

import "testing"

func TestAllowOwnershipStateMatrix(t *testing.T) {
	if !AllowOwnershipState("document.file.upload", DocumentStatusDraft, false) {
		t.Fatal("draft upload")
	}
	if AllowOwnershipState("document.file.upload", DocumentStatusSigned, true) {
		t.Fatal("signed upload")
	}
	if AllowOwnershipState("document.ready_for_signing", DocumentStatusDraft, false) {
		t.Fatal("ready without version")
	}
	if !AllowOwnershipState("document.ready_for_signing", DocumentStatusDraft, true) {
		t.Fatal("ready with version")
	}
	if AllowOwnershipState("document.cancel", DocumentStatusSigned, true) {
		t.Fatal("cancel signed")
	}
	if !AllowOwnershipState("document.cancel", DocumentStatusDraft, false) {
		t.Fatal("cancel draft")
	}
	if AllowOwnershipState("document.cancel", DocumentStatusCancelled, true) {
		t.Fatal("cancel cancelled")
	}
	if !AllowOwnershipState("document.archive", DocumentStatusAccepted, false) {
		t.Fatal("archive accepted")
	}
	if AllowOwnershipState("document.archive", DocumentStatusDraft, true) {
		t.Fatal("archive draft")
	}
	if AllowOwnershipState("document.create", DocumentStatusDraft, true) {
		t.Fatal("create is not an ownership operation")
	}
}
