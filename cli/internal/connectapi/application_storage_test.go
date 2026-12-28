package connectapi

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/chattocorp/chatto/cli/internal/authctx"
	"github.com/chattocorp/chatto/cli/internal/core"
	api "github.com/chattocorp/chatto/cli/internal/pb/chatto/api/v1"
	"github.com/stretchr/testify/require"
)

func TestApplicationStorageService(t *testing.T) {
	env := newConnectAPITestEnv(t)
	owner := env.viewer
	require.NoError(t, env.core.GrantUserPermission(env.ctx, core.SystemActorID, owner.Id, core.PermBotCreate))
	require.NoError(t, env.core.GrantUserPermission(env.ctx, core.SystemActorID, owner.Id, core.PermStorageUse))
	bot, err := env.core.CreateBot(env.ctx, owner.Id, "storage-api-bot", "Storage Bot")
	require.NoError(t, err)
	require.NoError(t, env.core.GrantUserPermission(env.ctx, core.SystemActorID, bot.User.Id, core.PermStorageUse))
	ctx := authctx.WithCredential(withCaller(env.ctx, bot.User), authctx.RuntimeCredential{Kind: authctx.RuntimeCredentialKindBotAPIKey, UserID: bot.User.Id, Handle: "validated-key"})
	service := &applicationStorageService{api: env.api}
	for _, key := range []string{"poll/b", "poll/a", "other"} {
		_, err := service.PutDocument(ctx, connect.NewRequest(&api.PutDocumentRequest{OwnerUserId: bot.User.Id, Key: key, Json: "null"}))
		require.NoError(t, err)
	}
	page, err := service.ListDocuments(ctx, connect.NewRequest(&api.ListDocumentsRequest{OwnerUserId: bot.User.Id, Prefix: "poll/", Page: &api.PageRequest{Limit: 1}}))
	require.NoError(t, err)
	require.Equal(t, "no-store", page.Header().Get("Cache-Control"))
	require.Equal(t, int64(2), page.Msg.Page.TotalCount)
	require.True(t, page.Msg.Page.HasMore)
	require.Equal(t, "poll/a", page.Msg.Documents[0].Key)
	next, err := service.ListDocuments(ctx, connect.NewRequest(&api.ListDocumentsRequest{OwnerUserId: bot.User.Id, Prefix: "poll/", Page: &api.PageRequest{Limit: 1, Offset: 1}}))
	require.NoError(t, err)
	require.Equal(t, "poll/b", next.Msg.Documents[0].Key)
	_, err = service.GetDocument(withCaller(env.ctx, owner), connect.NewRequest(&api.GetDocumentRequest{OwnerUserId: bot.User.Id, Key: "poll/a"}))
	require.Equal(t, connect.CodePermissionDenied, errorCode(err))
	_, err = service.GetDocument(env.ctx, connect.NewRequest(&api.GetDocumentRequest{OwnerUserId: bot.User.Id, Key: "poll/a"}))
	require.Equal(t, connect.CodeUnauthenticated, errorCode(err))
}
