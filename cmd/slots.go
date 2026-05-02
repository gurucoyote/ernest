package cmd

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SerializeAvailableSlots encodes a slice of AvailableSlot to JSON.
func SerializeAvailableSlots(slots []AvailableSlot) (string, error) {
	if slots == nil {
		slots = []AvailableSlot{}
	}
	b, err := json.Marshal(slots)
	if err != nil {
		return "", fmt.Errorf("marshal available slots: %w", err)
	}
	return string(b), nil
}

// DeserializeAvailableSlots decodes JSON back into AvailableSlot slice.
// Invalid orientation values are normalized to "upright".
func DeserializeAvailableSlots(data string) ([]AvailableSlot, error) {
	if data == "" {
		return []AvailableSlot{}, nil
	}
	var slots []AvailableSlot
	if err := json.Unmarshal([]byte(data), &slots); err != nil {
		return nil, fmt.Errorf("unmarshal available slots: %w", err)
	}
	// Validate and normalize orientation
	for i := range slots {
		s := &slots[i]
		s.Orientation = strings.ToLower(s.Orientation)
		switch s.Orientation {
		case "upright", "reversed":
			// valid
		default:
			// Normalize unknown values to upright
			s.Orientation = "upright"
		}
	}
	return slots, nil
}

// SerializeSpread encodes the spread (drawn cards) to JSON.
func SerializeSpread(spread []DrawnCard) (string, error) {
	if spread == nil {
		spread = []DrawnCard{}
	}
	b, err := json.Marshal(spread)
	if err != nil {
		return "", fmt.Errorf("marshal spread: %w", err)
	}
	return string(b), nil
}

// DeserializeSpread decodes JSON back into DrawnCard slice.
func DeserializeSpread(data string) ([]DrawnCard, error) {
	if data == "" {
		return []DrawnCard{}, nil
	}
	var spread []DrawnCard
	if err := json.Unmarshal([]byte(data), &spread); err != nil {
		return nil, fmt.Errorf("unmarshal spread: %w", err)
	}
	return spread, nil
}
