package core

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/chattocorp/chatto/cli/internal/authctx"
	"github.com/chattocorp/chatto/cli/internal/evtstream"
	api "github.com/chattocorp/chatto/cli/internal/pb/chatto/api/v1"
	evtv1 "github.com/chattocorp/chatto/cli/internal/pb/chatto/core/evt/v1"
	"github.com/chattocorp/chatto/pkg/events"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type applicationDocumentValue struct{ Key, JSON string }

// requireApplicationStorage derives both identities from a validated transport
// credential. No API-key handle, verifier, human owner, or client-selected app
// identity is a namespace. Call this again inside every write OCC attempt and
// after content hydration so revocation cannot leak a delayed read response.
func (c *ChattoCore) requireApplicationStorage(ctx context.Context, owner string) error {
	credential, ok := authctx.CredentialForContext(ctx)
	if !ok || credential.Kind != authctx.RuntimeCredentialKindBotAPIKey || credential.UserID != owner {
		return ErrPermissionDenied
	}
	return c.authorizeAtStableInputs(ctx, func() error {
		return c.ReadServerContentView(ctx, func(readCtx context.Context, _ uint64) error {
			isBot, human, exists := c.userModel.isBotAndOwner(owner)
			if !exists || !isBot || human == "" || c.userModel.users.Projection().Deactivated(owner) || c.userModel.users.Projection().Deactivated(human) {
				return ErrPermissionDenied
			}
			return c.requireServerPermission(readCtx, owner, PermStorageUse)
		})
	})
}

// Admission charges even denied self-namespace requests before the NATS
// authorization reads. Cross-account and unsupported credentials fail locally.
func (c *ChattoCore) admitApplicationStorage(ctx context.Context, owner string) error {
	credential, ok := authctx.CredentialForContext(ctx)
	if !ok || credential.Kind != authctx.RuntimeCredentialKindBotAPIKey || credential.UserID != owner {
		return ErrPermissionDenied
	}
	if err := c.allowRateLimit(ctx, "storage.request", owner); err != nil {
		return err
	}
	return c.requireApplicationStorage(ctx, owner)
}

func validApplicationKey(key string, prefix bool) bool {
	if (!prefix && key == "") || len(key) > maxApplicationKeyBytes || !utf8.ValidString(key) {
		return false
	}
	for _, r := range key {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// The first account PII key supplies a stable, domain-separated keyed lookup
// digest across content-key rotation. Reads never create missing keys. Account
// erasure destroys this key as well as the keys that encrypt historical values.
func (c *ChattoCore) applicationKeyDigest(ctx context.Context, owner, key string) (string, error) {
	purpose := evtv1.UserDEKPurpose_USER_DEK_PURPOSE_USER_PII
	record, ok, err := c.userModel.contentKeyAtEpoch(owner, purpose, 1)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("application storage lookup key is unavailable")
	}
	dek, err := c.unwrapUserDEK(ctx, record, purpose)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, dek.key)
	_, _ = mac.Write([]byte("chatto/application-storage-key/v1\x00"))
	raw, _ := json.Marshal([]string{owner, owner, key})
	_, _ = mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func (c *ChattoCore) applicationState(ctx context.Context, owner string) (applicationStorageState, uint64, error) {
	subject := evtstream.ApplicationStorageSubject(owner)
	seq, err := c.EventPublisher.LastSubjectSeq(ctx, subject)
	if err != nil {
		return applicationStorageState{}, 0, err
	}
	if seq != 0 {
		if err := c.applicationStorage.Projector().WaitFor(ctx, events.SubjectPosition(subject, seq)); err != nil {
			return applicationStorageState{}, 0, err
		}
	}
	return c.applicationStorage.Projection().state(owner), seq, nil
}

func (c *ChattoCore) openApplicationDocument(ctx context.Context, owner string, ref applicationDocumentRef) (*api.ApplicationDocument, error) {
	source, err := c.eventReader.EventAt(ctx, ref.Sequence)
	if err != nil {
		return nil, err
	}
	e := source.Event
	v := e.GetApplicationDocumentChanged()
	if source.Subject != evtstream.ApplicationStorageSubject(owner) || v == nil || v.OwnerUserId != owner || v.ApplicationId != owner || v.Document == nil {
		return nil, fmt.Errorf("invalid application document reference")
	}
	purpose := evtv1.UserDEKPurpose_USER_DEK_PURPOSE_USER_PII
	record, ok, err := c.userModel.contentKeyAtEpoch(owner, purpose, v.Document.ContentKeyEpoch)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("application document key is unavailable")
	}
	dek, err := c.unwrapUserDEK(ctx, record, purpose)
	if err != nil {
		return nil, err
	}
	raw, err := decryptUserPIIString(dek.key, e.Id, owner, evtstream.EventApplicationDocumentChanged, "application_document", v.Document)
	if err != nil {
		return nil, err
	}
	var value applicationDocumentValue
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return nil, fmt.Errorf("decode application document")
	}
	return &api.ApplicationDocument{OwnerUserId: owner, ApplicationId: v.ApplicationId, Key: value.Key, Json: value.JSON, Revision: e.Id, UpdatedAt: timestamppb.New(e.CreatedAt.AsTime())}, nil
}

// GetApplicationDocument reads only the authenticated bot's own namespace.
func (c *ChattoCore) GetApplicationDocument(ctx context.Context, owner, key string) (*api.ApplicationDocument, error) {
	if err := c.admitApplicationStorage(ctx, owner); err != nil {
		return nil, err
	}
	if !validApplicationKey(key, false) {
		return nil, invalidArgument("invalid application document key")
	}
	state, _, err := c.applicationState(ctx, owner)
	if err != nil {
		return nil, err
	}
	if len(state.Documents) == 0 {
		return nil, ErrNotFound
	}
	digest, err := c.applicationKeyDigest(ctx, owner, key)
	if err != nil {
		return nil, err
	}
	ref, ok := state.Documents[digest]
	if !ok || state.Erased {
		return nil, ErrNotFound
	}
	result, err := c.openApplicationDocument(ctx, owner, ref)
	if err != nil {
		return nil, err
	}
	if err := c.requireApplicationStorage(ctx, owner); err != nil {
		return nil, err
	}
	return result, nil
}

// ListApplicationDocuments bounds hydration by the namespace's document quota.
// Callers paginate after the literal prefix and authorization filters.
func (c *ChattoCore) ListApplicationDocuments(ctx context.Context, owner, prefix string) ([]*api.ApplicationDocument, error) {
	if err := c.admitApplicationStorage(ctx, owner); err != nil {
		return nil, err
	}
	if !validApplicationKey(prefix, true) {
		return nil, invalidArgument("invalid application document prefix")
	}
	state, _, err := c.applicationState(ctx, owner)
	if err != nil {
		return nil, err
	}
	result := make([]*api.ApplicationDocument, 0, len(state.Documents))
	for _, ref := range state.Documents {
		doc, err := c.openApplicationDocument(ctx, owner, ref)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(doc.Key, prefix) {
			result = append(result, doc)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Key < result[j].Key })
	if err := c.requireApplicationStorage(ctx, owner); err != nil {
		return nil, err
	}
	return result, nil
}

// PutApplicationDocument performs a conditional full replacement. The returned
// revision is an opaque event ID, never a broker sequence or subject.
func (c *ChattoCore) PutApplicationDocument(ctx context.Context, owner, key, value, expected string) (*api.ApplicationDocument, error) {
	return c.changeApplicationDocument(ctx, owner, key, value, expected, false)
}

// DeleteApplicationDocument is idempotent for absence, but never deletes a
// document recreated or changed after the caller's last successful read.
func (c *ChattoCore) DeleteApplicationDocument(ctx context.Context, owner, key, expected string) error {
	_, err := c.changeApplicationDocument(ctx, owner, key, "", expected, true)
	return err
}

func (c *ChattoCore) changeApplicationDocument(ctx context.Context, owner, key, value, expected string, remove bool) (*api.ApplicationDocument, error) {
	if err := c.admitApplicationStorage(ctx, owner); err != nil {
		return nil, err
	}
	if !validApplicationKey(key, false) || len(expected) > 128 || (remove && expected == "") {
		return nil, invalidArgument("invalid application document key or revision")
	}
	if !remove && (!utf8.ValidString(value) || len(value) > maxApplicationDocumentBytes || !json.Valid([]byte(value))) {
		return nil, invalidArgument("application document must be valid JSON of at most 16 KiB")
	}
	if err := c.allowRateLimit(ctx, "storage.write", owner); err != nil {
		return nil, err
	}
	if !remove {
		// Older accounts can lack a dedicated PII key. Only a write may
		// initialize one, through the account model's guarded lifecycle.
		if _, err := c.ensureActiveUserPIIDEK(ctx, owner); err != nil {
			return nil, err
		}
	} else {
		state, _, err := c.applicationState(ctx, owner)
		if err != nil {
			return nil, err
		}
		if len(state.Documents) == 0 {
			return nil, nil
		}
	}
	digest, err := c.applicationKeyDigest(ctx, owner, key)
	if err != nil {
		return nil, err
	}
	subject := evtstream.ApplicationStorageSubject(owner)
	for range 5 {
		state, seq, err := c.applicationState(ctx, owner)
		if err != nil {
			return nil, err
		}
		if err := c.requireApplicationStorage(ctx, owner); err != nil {
			return nil, err
		}
		if state.Erased {
			return nil, ErrPermissionDenied
		}
		old, exists := state.Documents[digest]
		if remove && !exists {
			return nil, nil
		}
		if old.Revision != expected {
			return nil, events.ErrConflict
		}
		payload := &evtv1.ApplicationDocumentChangedEvent{OwnerUserId: owner, ApplicationId: owner, KeyDigest: digest}
		event := newEvent(owner, &evtv1.Event{Event: &evtv1.Event_ApplicationDocumentChanged{ApplicationDocumentChanged: payload}})
		if !remove {
			payload.LiveBytes = uint64(len(key) + len(value))
			raw, _ := json.Marshal(applicationDocumentValue{Key: key, JSON: value})
			payload.Document, err = c.encryptUserPIIString(ctx, event.Id, owner, evtstream.EventApplicationDocumentChanged, "application_document", string(raw))
			if err != nil {
				return nil, err
			}
			if err := applicationPutQuota(state, old, exists, payload.LiveBytes, applicationEventCost(event), applicationDay(event.CreatedAt.AsTime())); err != nil {
				return nil, err
			}
		}
		published, err := c.EventPublisher.AppendAt(ctx, subject, event, events.ExpectSubjectSeq(seq))
		if errors.Is(err, events.ErrConflict) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := c.applicationStorage.Projector().WaitFor(ctx, events.SubjectPosition(subject, published)); err != nil {
			return nil, err
		}
		if err := c.requireApplicationStorage(ctx, owner); err != nil {
			return nil, err
		}
		if remove {
			return nil, nil
		}
		return &api.ApplicationDocument{OwnerUserId: owner, ApplicationId: owner, Key: key, Json: value, Revision: event.Id, UpdatedAt: event.CreatedAt}, nil
	}
	return nil, events.ErrConflict
}

// GetApplicationStorageUsage permits operational metadata access to bot
// managers without allowing them to retrieve document keys or content.
func (c *ChattoCore) GetApplicationStorageUsage(ctx context.Context, owner string) (*api.ApplicationStorageUsage, error) {
	credential, ok := authctx.CredentialForContext(ctx)
	if !ok {
		return nil, ErrPermissionDenied
	}
	if err := c.allowRateLimit(ctx, "storage.request", credential.UserID); err != nil {
		return nil, err
	}
	if credential.UserID == owner {
		if err := c.requireApplicationStorage(ctx, owner); err != nil {
			return nil, err
		}
	} else if err := c.authorizeAtStableInputs(ctx, func() error { _, err := c.requireBotManager(ctx, credential.UserID, owner); return err }); err != nil {
		return nil, err
	}
	s, _, err := c.applicationState(ctx, owner)
	if err != nil {
		return nil, err
	}
	daily := s.DailyBytes
	if applicationDay(time.Now()) > s.Day {
		daily = 0
	}
	return &api.ApplicationStorageUsage{DocumentCount: uint64(len(s.Documents)), LiveBytes: s.LiveBytes, RetainedBytes: s.RetainedBytes, WriteCount: s.Writes, DailyWriteBytes: daily, MaxDocuments: maxApplicationDocuments, MaxLiveBytes: maxApplicationLiveBytes, MaxRetainedBytes: maxApplicationRetainedBytes, MaxWrites: maxApplicationWrites, MaxDailyWriteBytes: maxApplicationDailyBytes, MaxDocumentBytes: maxApplicationDocumentBytes, MaxKeyBytes: maxApplicationKeyBytes}, nil
}

// applicationPutQuota uses the same namespace snapshot as the OCC decision.
func applicationPutQuota(state applicationStorageState, old applicationDocumentRef, exists bool, size, cost uint64, day int64) error {
	count := len(state.Documents)
	if !exists {
		count++
	}
	daily := state.DailyBytes
	if day > state.Day {
		daily = 0
	}
	if count > maxApplicationDocuments || state.LiveBytes-old.Bytes+size > maxApplicationLiveBytes || state.RetainedBytes+cost > maxApplicationRetainedBytes || state.Writes >= maxApplicationWrites || daily+cost > maxApplicationDailyBytes {
		return ErrLimitExceeded
	}
	return nil
}
