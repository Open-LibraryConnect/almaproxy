package server

import (
	"strings"
	"sync"
	"time"
)

// TagItem represents an RFID tag scanned on an antenna pad or workstation.
type TagItem struct {
	UID       string    `json:"uid"`
	ItemID    string    `json:"itemId"`
	AFI       string    `json:"afi"`
	Source    string    `json:"source"`
	ReaderID  string    `json:"readerId"`
	Channel   string    `json:"channel"`
	PartNo    int       `json:"partNo"`
	Parts     int       `json:"parts"`
	UsageType int       `json:"usageType"`
	LastSeen  time.Time `json:"lastSeen"`
	Active    bool      `json:"active"`
}

// TagStore provides thread-safe in-memory caching of active RFID tags for Alma TagService.
type TagStore struct {
	mu      sync.RWMutex
	tags    map[string]*TagItem
	maxTags int
}

// NewTagStore creates a new TagStore instance with the specified capacity.
func NewTagStore(maxTags int) *TagStore {
	if maxTags <= 0 {
		maxTags = 100
	}
	return &TagStore{
		tags:    make(map[string]*TagItem),
		maxTags: maxTags,
	}
}

// AddOrUpdateTag adds or updates a tag in the store and marks it as active.
func (s *TagStore) AddOrUpdateTag(tag *TagItem) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tag.LastSeen = time.Now()
	tag.Active = true
	s.tags[tag.UID] = tag
}

// GetActiveTags returns all currently active tags, optionally filtered by channel.
func (s *TagStore) GetActiveTags(channel string) []*TagItem {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []*TagItem
	for _, t := range s.tags {
		if !t.Active {
			continue
		}
		if channel != "" && channel != "*" && t.Channel != "" && !strings.EqualFold(t.Channel, channel) {
			continue
		}
		result = append(result, t)
	}
	return result
}

// ClearTags marks tags as inactive for the given channel or source.
func (s *TagStore) ClearTags(channel string, source string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, t := range s.tags {
		if channel != "" && channel != "*" && t.Channel != "" && !strings.EqualFold(t.Channel, channel) {
			continue
		}
		if source != "" && source != "*" && t.Source != "" && !strings.EqualFold(t.Source, source) {
			continue
		}
		t.Active = false
	}
}

// SetTagAFI updates the AFI value for a specific tag UID.
func (s *TagStore) SetTagAFI(uid string, afi string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, t := range s.tags {
		if strings.EqualFold(t.UID, uid) {
			t.AFI = afi
			return true
		}
	}
	return false
}

// FindTag searches for a tag by UID, ItemID/Barcode, or returns the first active tag.
func (s *TagStore) FindTag(uid string, barcode string, channel string) *TagItem {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if uid != "" {
		for _, t := range s.tags {
			if strings.EqualFold(t.UID, uid) {
				return t
			}
		}
	}
	if barcode != "" {
		for _, t := range s.tags {
			if strings.EqualFold(t.ItemID, barcode) {
				return t
			}
		}
	}
	for _, t := range s.tags {
		if !t.Active {
			continue
		}
		if channel != "" && channel != "*" && t.Channel != "" && !strings.EqualFold(t.Channel, channel) {
			continue
		}
		return t
	}
	return nil
}
