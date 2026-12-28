package core

import (
	"maps"
	"time"

	"github.com/chattocorp/chatto/cli/internal/evtstream"
	evtv1 "github.com/chattocorp/chatto/cli/internal/pb/chatto/core/evt/v1"
	"github.com/chattocorp/chatto/pkg/events"
	"google.golang.org/protobuf/proto"
)

// Allowances bound both current data and permanent encrypted history per bot.
// Deletes remain possible at a limit. At most maxApplicationDocuments final
// tombstones can exceed the history allowance; a put never refunds history.
const (
	maxApplicationDocumentBytes = 16 * 1024
	maxApplicationKeyBytes      = 128
	maxApplicationDocuments     = 128
	maxApplicationLiveBytes     = 1024 * 1024
	maxApplicationRetainedBytes = 64 * 1024 * 1024
	maxApplicationWrites        = 65536
	maxApplicationDailyBytes    = 1024 * 1024
	applicationEventOverhead    = 512 // Conservative allowance for subject and broker headers.
)

type applicationDocumentRef struct {
	Sequence uint64
	Bytes    uint64
	Revision string
}

type applicationStorageState struct {
	Documents                                    map[string]applicationDocumentRef
	LiveBytes, RetainedBytes, Writes, DailyBytes uint64
	Day                                          int64
	Erased                                       bool
}

// applicationStorageProjection retains no keys, JSON, or ciphertext. EVT is
// its sole restore authority. One owner namespace contains all its app keys.
type applicationStorageProjection struct {
	events.MemoryProjection
	owners   map[string]*applicationStorageState
	sequence uint64
}

func newApplicationStorageProjection() *applicationStorageProjection {
	return &applicationStorageProjection{owners: make(map[string]*applicationStorageState)}
}

func (p *applicationStorageProjection) Subjects() []string {
	return []string{evtstream.ApplicationStorageFilter(), evtstream.UserEventTypeFilter(evtstream.EventUserKeyShreddingRequested), evtstream.UserEventTypeFilter(evtstream.EventUserAccountDeleted)}
}

func applicationEventCost(e *evtv1.Event) uint64 {
	return uint64(proto.Size(e) + applicationEventOverhead)
}
func applicationDay(t time.Time) int64 { return t.UTC().Unix() / 86400 }

func (p *applicationStorageProjection) Apply(e *evtv1.Event, seq uint64) error {
	p.Lock()
	defer p.Unlock()
	if seq <= p.sequence {
		return nil
	}
	p.sequence = seq
	owner := ""
	switch v := e.GetEvent().(type) {
	case *evtv1.Event_UserKeyShreddingRequested:
		owner = v.UserKeyShreddingRequested.GetUserId()
	case *evtv1.Event_UserAccountDeleted:
		owner = v.UserAccountDeleted.GetUserId()
	}
	if owner != "" {
		p.owners[owner] = &applicationStorageState{Erased: true}
		return nil
	}
	v := e.GetApplicationDocumentChanged()
	if v == nil || v.OwnerUserId == "" || v.ApplicationId != v.OwnerUserId {
		return nil
	}
	s := p.owners[v.OwnerUserId]
	if s == nil {
		s = &applicationStorageState{Documents: make(map[string]applicationDocumentRef)}
		p.owners[v.OwnerUserId] = s
	}
	if s.Erased {
		return nil
	}
	day := applicationDay(e.CreatedAt.AsTime())
	if day > s.Day {
		s.Day, s.DailyBytes = day, 0
	}
	cost := applicationEventCost(e)
	s.RetainedBytes += cost
	s.DailyBytes += cost
	s.Writes++
	s.LiveBytes -= s.Documents[v.KeyDigest].Bytes
	delete(s.Documents, v.KeyDigest)
	if v.Document != nil {
		s.Documents[v.KeyDigest] = applicationDocumentRef{Sequence: seq, Bytes: v.LiveBytes, Revision: e.Id}
		s.LiveBytes += v.LiveBytes
	}
	return nil
}

func (p *applicationStorageProjection) state(owner string) applicationStorageState {
	p.RLock()
	defer p.RUnlock()
	s := p.owners[owner]
	if s == nil {
		return applicationStorageState{Documents: make(map[string]applicationDocumentRef)}
	}
	result := *s
	result.Documents = maps.Clone(s.Documents)
	return result
}

func (p *applicationStorageProjection) estimate() (int64, int64, []ProjectionAdminMetric) {
	p.RLock()
	defer p.RUnlock()
	var documents int64
	for _, s := range p.owners {
		documents += int64(len(s.Documents))
	}
	// Estimate per namespace and per digest/reference, including map overhead.
	return documents, int64(len(p.owners))*256 + documents*256, nil
}
