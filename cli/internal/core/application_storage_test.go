package core

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chattocorp/chatto/cli/internal/authctx"
	"github.com/chattocorp/chatto/cli/internal/evtstream"
	evtv1 "github.com/chattocorp/chatto/cli/internal/pb/chatto/core/evt/v1"
	"github.com/chattocorp/chatto/cli/internal/testutil"
	"github.com/chattocorp/chatto/pkg/events"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func applicationTestBot(t *testing.T, c *ChattoCore, suffix string) (context.Context, string, *Bot) {
	t.Helper()
	ctx := testContext(t)
	owner, err := c.CreateUser(ctx, SystemActorID, "storage-owner-"+suffix, "Owner", "")
	require.NoError(t, err)
	allowBotCreation(t, ctx, c, owner.Id)
	require.NoError(t, c.GrantUserPermission(ctx, SystemActorID, owner.Id, PermStorageUse))
	bot, err := c.CreateBot(ctx, owner.Id, "storage-bot-"+suffix, "Bot")
	require.NoError(t, err)
	require.NoError(t, c.GrantUserPermission(ctx, SystemActorID, bot.User.Id, PermStorageUse))
	return applicationBotContext(t, c, ctx, bot.APIKey), owner.Id, bot
}

func applicationBotContext(t *testing.T, c *ChattoCore, ctx context.Context, key string) context.Context {
	t.Helper()
	user, verifier, err := c.ValidateBotAPIKeyCredential(ctx, key)
	require.NoError(t, err)
	return authctx.WithCredential(ctx, authctx.RuntimeCredential{Kind: authctx.RuntimeCredentialKindBotAPIKey, UserID: user.Id, Handle: "validated-bot-key", BotAPIKeyVerifier: verifier})
}

func TestApplicationStorageAccessAndRevisions(t *testing.T) {
	c, _ := setupTestCore(t)
	ctx, owner, bot := applicationTestBot(t, c, "access")
	id := bot.User.Id
	_, missingErr := c.GetApplicationDocument(ctx, id, "missing")
	require.ErrorIs(t, missingErr, ErrNotFound)
	require.NoError(t, c.DeleteApplicationDocument(ctx, id, "missing", "old-revision"))
	require.NoError(t, ValidatePermission(PermStorageUse))
	for _, scope := range []PermissionScope{ScopeRoom, ScopeGroup, ScopeDM} {
		require.False(t, PermissionAppliesAtScope(PermStorageUse, scope))
	}
	require.NotContains(t, DefaultEveryonePermissions(), PermStorageUse)
	require.NotContains(t, DefaultAdminPermissions(), PermStorageUse)
	require.NoError(t, c.ClearUserPermissionState(testContext(t), SystemActorID, id, PermStorageUse))
	_, err := c.PutApplicationDocument(ctx, id, "poll/one", `{"votes":{}}`, "")
	require.ErrorIs(t, err, ErrPermissionDenied)
	require.NoError(t, c.GrantUserPermission(testContext(t), SystemActorID, id, PermStorageUse))
	first, err := c.PutApplicationDocument(ctx, id, "poll/one", `{"votes":{}}`, "")
	require.NoError(t, err)
	require.Equal(t, id, first.OwnerUserId)
	require.Equal(t, id, first.ApplicationId)
	_, err = c.PutApplicationDocument(ctx, id, "poll/one", `null`, "")
	require.ErrorIs(t, err, events.ErrConflict)
	second, err := c.PutApplicationDocument(ctx, id, "poll/one", `{"votes":{"voter":1}}`, first.Revision)
	require.NoError(t, err)
	require.NotEqual(t, first.Revision, second.Revision)
	require.ErrorIs(t, c.DeleteApplicationDocument(ctx, id, "poll/one", first.Revision), events.ErrConflict)
	require.NoError(t, c.DenyUserPermission(testContext(t), SystemActorID, owner, PermStorageUse))
	_, err = c.GetApplicationDocument(ctx, id, "poll/one")
	require.ErrorIs(t, err, ErrPermissionDenied)
	require.NoError(t, c.ClearUserPermissionState(testContext(t), SystemActorID, owner, PermStorageUse))
	require.NoError(t, c.GrantUserPermission(testContext(t), SystemActorID, owner, PermStorageUse))
	require.NoError(t, c.DeleteApplicationDocument(ctx, id, "poll/one", second.Revision))
	require.NoError(t, c.DeleteApplicationDocument(ctx, id, "poll/one", second.Revision))
	_, err = c.GetApplicationDocument(ctx, id, "poll/one")
	require.ErrorIs(t, err, ErrNotFound)
	recreated, err := c.PutApplicationDocument(ctx, id, "poll/one", `null`, "")
	require.NoError(t, err)
	require.ErrorIs(t, c.DeleteApplicationDocument(ctx, id, "poll/one", second.Revision), events.ErrConflict)
	require.NotEqual(t, recreated.Revision, second.Revision)
}

func TestApplicationStorageIsolationAndKeyReplacement(t *testing.T) {
	c, _ := setupTestCore(t)
	ctx, owner, bot := applicationTestBot(t, c, "identity")
	otherCtx, _, other := applicationTestBot(t, c, "other")
	doc, err := c.PutApplicationDocument(ctx, bot.User.Id, "poll/a", `{"votes":[1]}`, "")
	require.NoError(t, err)
	_, err = c.GetApplicationDocument(otherCtx, bot.User.Id, doc.Key)
	require.ErrorIs(t, err, ErrPermissionDenied)
	_, err = c.PutApplicationDocument(otherCtx, bot.User.Id, doc.Key, `null`, doc.Revision)
	require.ErrorIs(t, err, ErrPermissionDenied)
	require.ErrorIs(t, c.DeleteApplicationDocument(otherCtx, bot.User.Id, doc.Key, doc.Revision), ErrPermissionDenied)
	_, err = c.ListApplicationDocuments(otherCtx, bot.User.Id, "")
	require.ErrorIs(t, err, ErrPermissionDenied)
	_, err = c.GetApplicationDocument(ctx, other.User.Id, doc.Key)
	require.ErrorIs(t, err, ErrPermissionDenied)
	for _, kind := range []authctx.RuntimeCredentialKind{authctx.RuntimeCredentialKindBearerToken, authctx.RuntimeCredentialKindCookieSession, "incoming_webhook"} {
		human := authctx.WithCredential(testContext(t), authctx.RuntimeCredential{Kind: kind, UserID: owner, Handle: "session"})
		_, err := c.GetApplicationDocument(human, bot.User.Id, doc.Key)
		require.ErrorIs(t, err, ErrPermissionDenied)
	}
	_, err = c.GetApplicationDocument(testContext(t), bot.User.Id, doc.Key)
	require.ErrorIs(t, err, ErrPermissionDenied)
	issued, err := c.CreateBotAPIKey(testContext(t), owner, bot.User.Id, "Replacement")
	require.NoError(t, err)
	replacementCtx := applicationBotContext(t, c, testContext(t), issued.Credential)
	read, err := c.GetApplicationDocument(replacementCtx, bot.User.Id, doc.Key)
	require.NoError(t, err)
	require.Equal(t, doc.Revision, read.Revision)
	require.Equal(t, doc.ApplicationId, read.ApplicationId)
	_, err = c.RevokeBotAPIKey(testContext(t), owner, bot.User.Id, bot.APIKeyID)
	require.NoError(t, err)
	_, err = c.ValidateBotAPIKey(testContext(t), bot.APIKey)
	require.Error(t, err)
	_, err = c.GetApplicationDocument(replacementCtx, bot.User.Id, doc.Key)
	require.NoError(t, err)
	require.NoError(t, c.AssignAdminRole(testContext(t), owner))
	newOwner, err := c.CreateUser(testContext(t), SystemActorID, "storage-new-owner", "New owner", "")
	require.NoError(t, err)
	_, err = c.ReassignBotOwner(testContext(t), owner, bot.User.Id, newOwner.Id)
	require.NoError(t, err)
	_, err = c.GetApplicationDocument(replacementCtx, bot.User.Id, doc.Key)
	require.ErrorIs(t, err, ErrPermissionDenied)
	require.NoError(t, c.GrantUserPermission(testContext(t), SystemActorID, newOwner.Id, PermStorageUse))
	read, err = c.GetApplicationDocument(replacementCtx, bot.User.Id, doc.Key)
	require.NoError(t, err)
	require.Equal(t, doc.ApplicationId, read.ApplicationId)
	require.NoError(t, c.SetUserDeactivated(testContext(t), owner, bot.User.Id, true))
	_, err = c.GetApplicationDocument(replacementCtx, bot.User.Id, doc.Key)
	require.ErrorIs(t, err, ErrPermissionDenied)
}

func TestApplicationStorageReplayEncryptionAndErasure(t *testing.T) {
	ns, _ := testutil.StartNATS(t)
	first := startReplica(t, ns, testCoreConfig())
	ctx, owner, bot := applicationTestBot(t, first, "replay")
	doc, err := first.PutApplicationDocument(ctx, bot.User.Id, "poll/private-key", `{"secret":"unique private ballot"}`, "")
	require.NoError(t, err)
	history, _, err := first.EventPublisher.SubjectEvents(testContext(t), evtstream.ApplicationStorageSubject(bot.User.Id))
	require.NoError(t, err)
	raw, err := proto.Marshal(history[0])
	require.NoError(t, err)
	require.NotContains(t, string(raw), "unique private ballot")
	require.NotContains(t, string(raw), "private-key")
	second := startReplica(t, ns, testCoreConfig())
	secondCtx := applicationBotContext(t, second, testContext(t), bot.APIKey)
	read, err := second.GetApplicationDocument(secondCtx, bot.User.Id, doc.Key)
	require.NoError(t, err)
	require.Equal(t, doc.Json, read.Json)
	require.Equal(t, doc.Revision, read.Revision)
	require.NoError(t, first.DeleteUser(testContext(t), owner, bot.User.Id))
	_, err = second.GetApplicationDocument(secondCtx, bot.User.Id, doc.Key)
	require.ErrorIs(t, err, ErrPermissionDenied)
	require.NoError(t, second.applicationStorage.Projector().WaitForCurrent(testContext(t)))
	require.Empty(t, second.applicationStorage.Projection().state(bot.User.Id).Documents)
	third := startReplica(t, ns, testCoreConfig())
	require.Empty(t, third.applicationStorage.Projection().state(bot.User.Id).Documents)
	require.True(t, third.applicationStorage.Projection().state(bot.User.Id).Erased)
}

func TestApplicationStorageQuotaAcrossReplicas(t *testing.T) {
	ns, _ := testutil.StartNATS(t)
	first := startReplica(t, ns, testCoreConfig())
	ctx, _, bot := applicationTestBot(t, first, "quota")
	// Seed one large live allocation through EVT, without writing 1 MiB of test
	// content. The production write paths still race on authoritative OCC state.
	seed := newEvent(bot.User.Id, &evtv1.Event{Event: &evtv1.Event_ApplicationDocumentChanged{ApplicationDocumentChanged: &evtv1.ApplicationDocumentChangedEvent{OwnerUserId: bot.User.Id, ApplicationId: bot.User.Id, KeyDigest: "seed", Document: &evtv1.EncryptedUserString{}, LiveBytes: maxApplicationLiveBytes - 10}}})
	_, err := first.EventPublisher.AppendAt(testContext(t), evtstream.ApplicationStorageSubject(bot.User.Id), seed, events.ExpectSubjectSeq(0))
	require.NoError(t, err)
	second := startReplica(t, ns, testCoreConfig())
	secondCtx := applicationBotContext(t, second, testContext(t), bot.APIKey)
	results := make(chan error, 2)
	go func() { _, err := first.PutApplicationDocument(ctx, bot.User.Id, "a", `"vote"`, ""); results <- err }()
	go func() {
		_, err := second.PutApplicationDocument(secondCtx, bot.User.Id, "b", `"vote"`, "")
		results <- err
	}()
	var successes, exhausted int
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, ErrLimitExceeded) {
			exhausted++
		} else {
			t.Fatal(err)
		}
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, exhausted)
	usage, err := first.GetApplicationStorageUsage(ctx, bot.User.Id)
	require.NoError(t, err)
	require.LessOrEqual(t, usage.LiveBytes, uint64(maxApplicationLiveBytes))
}

func TestApplicationStorageValidationListingAndHistory(t *testing.T) {
	c, _ := setupTestCore(t)
	ctx, _, bot := applicationTestBot(t, c, "bounds")
	streamBefore, err := c.storage.serverEvtStream.Info(testContext(t))
	require.NoError(t, err)
	for _, key := range []string{"", "bad\nkey", strings.Repeat("x", 129), string([]byte{0xff})} {
		_, err := c.PutApplicationDocument(ctx, bot.User.Id, key, `null`, "")
		require.Error(t, err)
	}
	for _, value := range []string{"", "{", strings.Repeat(" ", maxApplicationDocumentBytes+1)} {
		_, err := c.PutApplicationDocument(ctx, bot.User.Id, "a", value, "")
		require.Error(t, err)
	}
	for _, key := range []string{"poll/b", "other/c", "poll/a"} {
		_, err := c.PutApplicationDocument(ctx, bot.User.Id, key, `null`, "")
		require.NoError(t, err)
	}
	list, err := c.ListApplicationDocuments(ctx, bot.User.Id, "poll/")
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, "poll/a", list[0].Key)
	before, err := c.GetApplicationStorageUsage(ctx, bot.User.Id)
	require.NoError(t, err)
	require.NoError(t, c.DeleteApplicationDocument(ctx, bot.User.Id, list[0].Key, list[0].Revision))
	after, err := c.GetApplicationStorageUsage(ctx, bot.User.Id)
	require.NoError(t, err)
	require.Less(t, after.LiveBytes, before.LiveBytes)
	require.Greater(t, after.RetainedBytes, before.RetainedBytes)
	require.Greater(t, after.WriteCount, before.WriteCount)
	// Account deletion and replay do not require decrypting any projection data.
	p := newApplicationStorageProjection()
	history, _, err := c.EventPublisher.SubjectEvents(testContext(t), evtstream.ApplicationStorageSubject(bot.User.Id))
	require.NoError(t, err)
	for i, event := range history {
		require.NoError(t, p.Apply(event, uint64(i+1)))
	}
	_, bytes, _ := p.estimate()
	require.Less(t, bytes, int64(4096))
	require.Equal(t, after.LiveBytes, p.state(bot.User.Id).LiveBytes)
	require.Equal(t, after.RetainedBytes, p.state(bot.User.Id).RetainedBytes)
	require.NoError(t, p.Apply(history[len(history)-1], uint64(len(history))))
	require.Equal(t, after.RetainedBytes, p.state(bot.User.Id).RetainedBytes)
	streamAfter, err := c.storage.serverEvtStream.Info(testContext(t))
	require.NoError(t, err)
	storedBytes := streamAfter.State.Bytes - streamBefore.State.Bytes
	require.GreaterOrEqual(t, after.RetainedBytes, storedBytes, "history accounting must cover actual broker record bytes")
	t.Logf("4 storage facts: EVT stored bytes=%d, billed history bytes=%d, projection estimate=%d bytes", storedBytes, after.RetainedBytes, bytes)
	require.NotZero(t, applicationDay(time.Now()))
}

func TestApplicationStorageQuotaBoundaries(t *testing.T) {
	cases := []struct {
		name       string
		state      applicationStorageState
		size, cost uint64
		want       error
	}{
		{name: "exact live limit", state: applicationStorageState{}, size: maxApplicationLiveBytes, cost: 1},
		{name: "live bytes", state: applicationStorageState{LiveBytes: maxApplicationLiveBytes}, size: 1, cost: 1, want: ErrLimitExceeded},
		{name: "retained history", state: applicationStorageState{RetainedBytes: maxApplicationRetainedBytes}, size: 1, cost: 1, want: ErrLimitExceeded},
		{name: "write count", state: applicationStorageState{Writes: maxApplicationWrites}, size: 1, cost: 1, want: ErrLimitExceeded},
		{name: "same day budget", state: applicationStorageState{Day: 10, DailyBytes: maxApplicationDailyBytes}, size: 1, cost: 1, want: ErrLimitExceeded},
		{name: "previous day budget resets", state: applicationStorageState{Day: 9, DailyBytes: maxApplicationDailyBytes}, size: 1, cost: 1},
		{name: "clock rollback does not reset", state: applicationStorageState{Day: 11, DailyBytes: maxApplicationDailyBytes}, size: 1, cost: 1, want: ErrLimitExceeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, applicationPutQuota(tc.state, applicationDocumentRef{}, false, tc.size, tc.cost, 10), tc.want)
		})
	}
	full := applicationStorageState{Documents: make(map[string]applicationDocumentRef)}
	for i := range maxApplicationDocuments {
		full.Documents[string(rune(i))] = applicationDocumentRef{}
	}
	require.ErrorIs(t, applicationPutQuota(full, applicationDocumentRef{}, false, 1, 1, 10), ErrLimitExceeded)
	require.NoError(t, applicationPutQuota(full, applicationDocumentRef{}, true, 1, 1, 10))
}

// Report finite replay, retained payload, and index costs without starting a
// server or running a workload against the user's Mac.
func BenchmarkApplicationStorageReplay(b *testing.B) {
	event := newEvent("bot", &evtv1.Event{Event: &evtv1.Event_ApplicationDocumentChanged{ApplicationDocumentChanged: &evtv1.ApplicationDocumentChangedEvent{OwnerUserId: "bot", ApplicationId: "bot", KeyDigest: "digest", Document: &evtv1.EncryptedUserString{EncryptedValue: make([]byte, 4096), Nonce: make([]byte, 24), ContentKeyEpoch: 1}, LiveBytes: 4096}}})
	var indexBytes int64
	b.ReportAllocs()
	for range b.N {
		p := newApplicationStorageProjection()
		for i := range 1000 {
			_ = p.Apply(event, uint64(i+1))
		}
		_, indexBytes, _ = p.estimate()
		if len(p.state("bot").Documents) != 1 {
			b.Fatal("replay must retain one current reference")
		}
	}
	b.ReportMetric(float64(indexBytes), "index-bytes")
	b.ReportMetric(float64(applicationEventCost(event)*1000), "billed-history-bytes")
	b.ReportMetric(float64(proto.Size(event)*1000), "protobuf-bytes")
}

func TestApplicationStorageDeniedRequestsAreLimited(t *testing.T) {
	c, _ := setupTestCore(t)
	ctx, _, bot := applicationTestBot(t, c, "denied-rate")
	now := time.Now()
	c.rateLimiter = newRateLimiter(c.storage.memoryCacheKV, func() time.Time { return now })
	require.NoError(t, c.ClearUserPermissionState(testContext(t), SystemActorID, bot.User.Id, PermStorageUse))
	for range 40 {
		_, err := c.GetApplicationDocument(ctx, bot.User.Id, "missing")
		require.ErrorIs(t, err, ErrPermissionDenied)
	}
	_, err := c.GetApplicationDocument(ctx, bot.User.Id, "missing")
	var limited *RateLimitedError
	require.ErrorAs(t, err, &limited)
}
