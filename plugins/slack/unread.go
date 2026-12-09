package slack

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	todoTab   = "slack"
	unreadTab = "slack-unread"

	// unreadTypes are the activity feed's kinds for a mention of you, your groups or the channel, and for a DM.
	unreadTypes = "at_user,at_user_group,at_channel,at_everyone,dm"
	unreadPages = 4
)

// changesUnread reports whether the unread mentions and DMs may differ after the event: a read marker or badge count moved, or a DM or mention arrived.
func changesUnread(data []byte) bool {
	var ev struct {
		Type    string `json:"type"`
		Channel string `json:"channel"`
		Text    string `json:"text"`
	}
	if json.Unmarshal(data, &ev) != nil {
		return false
	}
	if ev.Type != "message" {
		return strings.HasSuffix(ev.Type, "_marked") || ev.Type == "badge_counts_updated" || ev.Type == "activity"
	}
	return strings.HasPrefix(ev.Channel, "D") || strings.Contains(ev.Text, "<@") || strings.Contains(ev.Text, "<!")
}

type feedItem struct {
	IsUnread bool `json:"is_unread"`
	Item     struct {
		Type    string `json:"type"`
		Message struct {
			Ts      string `json:"ts"`
			Channel string `json:"channel"`
		} `json:"message"`
		BundleInfo struct {
			Payload struct {
				DMEntry struct {
					LatestMessage struct {
						Ts      string `json:"ts"`
						Channel string `json:"channel"`
					} `json:"latest_message"`
				} `json:"dm_entry"`
			} `json:"payload"`
		} `json:"bundle_info"`
	} `json:"item"`
}

// saved gives the message the feed item points at, shaped like a saved item so the same lookups fill it in.
func (f feedItem) saved() (savedItem, bool) {
	channel, ts := f.Item.Message.Channel, f.Item.Message.Ts
	if f.Item.Type == "dm" {
		m := f.Item.BundleInfo.Payload.DMEntry.LatestMessage
		channel, ts = m.Channel, m.Ts
	}
	if channel == "" || ts == "" {
		return savedItem{}, false
	}
	sec, _ := strconv.ParseInt(strings.SplitN(ts, ".", 2)[0], 10, 64)
	return savedItem{ItemID: channel, ItemType: "message", Ts: ts, DateCreated: sec}, true
}

// loadUnread pages through the activity feed's unread mentions and DMs, newest first.
func (l *Later) loadUnread(ctx context.Context) ([]savedItem, error) {
	var items []savedItem
	seen := map[string]bool{}
	cursor := ""
	for range unreadPages {
		params := url.Values{"types": {unreadTypes}, "mode": {"chrono_reads_and_unreads"}, "unread_only": {"true"}, "limit": {"50"}}
		if cursor != "" {
			params.Set("cursor", cursor)
		}
		body, err := l.client.Call(ctx, "activity.feed", params)
		if err != nil {
			return nil, err
		}
		var page struct {
			Items            []feedItem `json:"items"`
			ResponseMetadata struct {
				NextCursor string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("decoding activity.feed: %w", err)
		}
		for _, fi := range page.Items {
			it, ok := fi.saved()
			if !ok || !fi.IsUnread || seen[it.key()] {
				continue
			}
			seen[it.key()] = true
			items = append(items, it)
		}
		cursor = page.ResponseMetadata.NextCursor
		if cursor == "" {
			break
		}
	}
	return items, nil
}

func sameItems(a, b []savedItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].key() != b[i].key() {
			return false
		}
	}
	return true
}
