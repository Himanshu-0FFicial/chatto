package connectapi

import (
	"context"

	"connectrpc.com/connect"
	api "github.com/chattocorp/chatto/cli/internal/pb/chatto/api/v1"
)

type applicationStorageService struct{ api *API }

func storageResponse[T any](value *T) *connect.Response[T] {
	response := connect.NewResponse(value)
	response.Header().Set("Cache-Control", "no-store")
	return response
}

func (s *applicationStorageService) GetDocument(ctx context.Context, req *connect.Request[api.GetDocumentRequest]) (*connect.Response[api.GetDocumentResponse], error) {
	if _, err := requireCaller(ctx); err != nil {
		return nil, err
	}
	document, err := s.api.core.GetApplicationDocument(ctx, req.Msg.OwnerUserId, req.Msg.Key)
	if err != nil {
		return nil, err
	}
	return storageResponse(&api.GetDocumentResponse{Document: document}), nil
}

func (s *applicationStorageService) PutDocument(ctx context.Context, req *connect.Request[api.PutDocumentRequest]) (*connect.Response[api.PutDocumentResponse], error) {
	if _, err := requireCaller(ctx); err != nil {
		return nil, err
	}
	document, err := s.api.core.PutApplicationDocument(ctx, req.Msg.OwnerUserId, req.Msg.Key, req.Msg.Json, req.Msg.ExpectedRevision)
	if err != nil {
		return nil, err
	}
	return storageResponse(&api.PutDocumentResponse{Document: document}), nil
}

func (s *applicationStorageService) DeleteDocument(ctx context.Context, req *connect.Request[api.DeleteDocumentRequest]) (*connect.Response[api.DeleteDocumentResponse], error) {
	if _, err := requireCaller(ctx); err != nil {
		return nil, err
	}
	if err := s.api.core.DeleteApplicationDocument(ctx, req.Msg.OwnerUserId, req.Msg.Key, req.Msg.ExpectedRevision); err != nil {
		return nil, err
	}
	return storageResponse(&api.DeleteDocumentResponse{}), nil
}

func (s *applicationStorageService) ListDocuments(ctx context.Context, req *connect.Request[api.ListDocumentsRequest]) (*connect.Response[api.ListDocumentsResponse], error) {
	if _, err := requireCaller(ctx); err != nil {
		return nil, err
	}
	documents, err := s.api.core.ListApplicationDocuments(ctx, req.Msg.OwnerUserId, req.Msg.Prefix)
	if err != nil {
		return nil, err
	}
	limit, offset := apiPagination(req.Msg.Page, 20, 100)
	page, total, more := apiSlicePage(documents, limit, offset)
	return storageResponse(&api.ListDocumentsResponse{Documents: page, Page: apiPageInfo(total, more)}), nil
}

func (s *applicationStorageService) GetUsage(ctx context.Context, req *connect.Request[api.GetUsageRequest]) (*connect.Response[api.GetUsageResponse], error) {
	if _, err := requireCaller(ctx); err != nil {
		return nil, err
	}
	usage, err := s.api.core.GetApplicationStorageUsage(ctx, req.Msg.OwnerUserId)
	if err != nil {
		return nil, err
	}
	return storageResponse(&api.GetUsageResponse{Usage: usage}), nil
}
