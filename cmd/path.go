package cmd

import (
	"fmt"
	"strings"
)

// parseRoomPath extracts deck-id and room-id from a URL path.
// Expected pattern: <basePath>/<deck-id>/<room-id>/<remaining...>
//
// Returns:
//   - "", "/", nil              if path is exactly basePath or basePath+"/" (no room specified)
//   - deck, room, remaining, nil  if path starts with basePath/deck/room/
//   - "", "", "", error          if deck is present but room is missing
//   - "", "", path, nil           if path does not start with basePath at all
func parseRoomPath(path string, basePath string) (deckID, roomID, remaining string, err error) {
	// Normalize basePath: ensure it starts with / and has no trailing /
	if basePath != "" {
		if !strings.HasPrefix(basePath, "/") {
			basePath = "/" + basePath
		}
		basePath = strings.TrimRight(basePath, "/")
	}

	// Exact match on basePath: signal no room specified
	if path == basePath || path == basePath+"/" {
		return "", "", "/", nil
	}
	if basePath == "" && path == "/" {
		return "", "", "/", nil
	}

	// Strip basePath prefix to find the deck/room segments
	var afterBase string
	if basePath == "" {
		if !strings.HasPrefix(path, "/") {
			return "", "", path, nil
		}
		afterBase = strings.TrimPrefix(path, "/")
	} else {
		prefix := basePath + "/"
		if !strings.HasPrefix(path, prefix) {
			return "", "", path, nil
		}
		afterBase = strings.TrimPrefix(path, prefix)
	}

	// Split into deck, room, and remaining path
	parts := strings.SplitN(afterBase, "/", 3)

	// Validate deck and room segments
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		if len(parts) == 1 && parts[0] != "" {
			return "", "", "", fmt.Errorf("missing room segment in path %q", path)
		}
		return "", "", "", fmt.Errorf("missing room segment in path %q", path)
	}

	deckID = parts[0]
	roomID = parts[1]
	if len(parts) == 3 {
		remaining = "/" + parts[2]
	} else {
		remaining = "/"
	}
	return deckID, roomID, remaining, nil
}
