package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// mediaLookupPageSize is how many records each GET /api/v1/media page asks for
// while searching for a single media ID.
const mediaLookupPageSize = 100

// errMediaNotFound reports that the requested media ID is not in Seerr.
var errMediaNotFound = fmt.Errorf("media not found")

// fetchMediaByID returns the raw JSON record for one Seerr media ID.
//
// Seerr, Jellyseerr and Overseerr have no GET /api/v1/media/{id} route (the
// OpenAPI validator answers 405 and the router has no handler), so the record
// is located through the paged GET /api/v1/media list. That list is ordered by
// id descending by default, so paging stops as soon as a page reaches IDs
// below the target. It returns errMediaNotFound when the ID is absent.
func fetchMediaByID(ctx context.Context, client *APIClient, mediaID string) (json.RawMessage, error) {
	target, err := strconv.ParseInt(mediaID, 10, 64)
	if err != nil || target <= 0 {
		return nil, fmt.Errorf("invalid Seerr media ID %q: must be a positive integer", mediaID)
	}

	skip := 0
	for {
		endpoint := fmt.Sprintf("/api/v1/media?take=%d&skip=%d", mediaLookupPageSize, skip)
		res, err := client.Request(ctx, "GET", endpoint, "", nil)
		if err != nil {
			return nil, err
		}
		if !StatusIsOK(res.StatusCode) {
			return nil, fmt.Errorf("status %d: %s", res.StatusCode, string(res.Body))
		}

		var page struct {
			Results []json.RawMessage `json:"results"`
		}
		if err := json.Unmarshal(res.Body, &page); err != nil {
			return nil, fmt.Errorf("failed to parse media list response: %w", err)
		}

		passedTarget := false
		for _, raw := range page.Results {
			var item struct {
				ID any `json:"id"`
			}
			if err := json.Unmarshal(raw, &item); err != nil {
				return nil, fmt.Errorf("failed to parse media list item: %w", err)
			}
			id, ok := int64ValueFromAny(item.ID)
			if !ok {
				continue
			}
			if id == target {
				return raw, nil
			}
			if id < target {
				passedTarget = true
			}
		}

		if passedTarget || len(page.Results) < mediaLookupPageSize {
			return nil, errMediaNotFound
		}
		skip += len(page.Results)
	}
}
