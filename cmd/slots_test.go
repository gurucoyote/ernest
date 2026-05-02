package cmd

import (
	"testing"
)

func TestSerializeDeserializeAvailableSlots_Roundtrip(t *testing.T) {
	slots := []AvailableSlot{
		{CardID: "ace_hearts", Orientation: "upright"},
		{CardID: "king_spades", Orientation: "reversed"},
		{CardID: "dragon", Orientation: "upright"},
	}

	data, err := SerializeAvailableSlots(slots)
	if err != nil {
		t.Fatalf("SerializeAvailableSlots failed: %v", err)
	}

	got, err := DeserializeAvailableSlots(data)
	if err != nil {
		t.Fatalf("DeserializeAvailableSlots failed: %v", err)
	}

	if len(got) != len(slots) {
		t.Fatalf("got %d slots, want %d", len(got), len(slots))
	}
	for i, s := range slots {
		if got[i].CardID != s.CardID {
			t.Errorf("slot[%d].CardID = %q, want %q", i, got[i].CardID, s.CardID)
		}
		if got[i].Orientation != s.Orientation {
			t.Errorf("slot[%d].Orientation = %q, want %q", i, got[i].Orientation, s.Orientation)
		}
	}
}

func TestSerializeAvailableSlots_EmptyAndNil(t *testing.T) {
	// Nil should produce empty JSON array
	data, err := SerializeAvailableSlots(nil)
	if err != nil {
		t.Fatalf("SerializeAvailableSlots(nil) failed: %v", err)
	}
	if data != "[]" {
		t.Errorf("SerializeAvailableSlots(nil) = %q, want []", data)
	}

	// Empty slice same
	data, err = SerializeAvailableSlots([]AvailableSlot{})
	if err != nil {
		t.Fatalf("SerializeAvailableSlots([]) failed: %v", err)
	}
	if data != "[]" {
		t.Errorf("SerializeAvailableSlots([]) = %q, want []", data)
	}
}

func TestDeserializeAvailableSlots_EmptyString(t *testing.T) {
	slots, err := DeserializeAvailableSlots("")
	if err != nil {
		t.Fatalf("DeserializeAvailableSlots(\"\") failed: %v", err)
	}
	if len(slots) != 0 {
		t.Errorf("got %d slots, want 0", len(slots))
	}
}

func TestDeserializeAvailableSlots_InvalidOrientationNormalizes(t *testing.T) {
	// Simulate bad orientation in JSON
	data := `[{"card_id":"x","orientation":"INVALID"}]`
	slots, err := DeserializeAvailableSlots(data)
	if err != nil {
		t.Fatalf("DeserializeAvailableSlots failed: %v", err)
	}
	if len(slots) != 1 {
		t.Fatalf("got %d slots, want 1", len(slots))
	}
	if slots[0].Orientation != "upright" {
		t.Errorf("orientation = %q, want upright (normalized from unknown)", slots[0].Orientation)
	}
}

func TestDeserializeAvailableSlots_CaseInsensitive(t *testing.T) {
	data := `[{"card_id":"x","orientation":"UPRIGHT"},{"card_id":"y","orientation":"ReVersed"}]`
	slots, err := DeserializeAvailableSlots(data)
	if err != nil {
		t.Fatalf("DeserializeAvailableSlots failed: %v", err)
	}
	if slots[0].Orientation != "upright" {
		t.Errorf("slot[0].Orientation = %q, want upright", slots[0].Orientation)
	}
	if slots[1].Orientation != "reversed" {
		t.Errorf("slot[1].Orientation = %q, want reversed", slots[1].Orientation)
	}
}

func TestSerializeDeserializeAvailableSlots_JSONStructure(t *testing.T) {
	// Verify the JSON keys match the spec: card_id and orientation
	slots := []AvailableSlot{
		{CardID: "ace_hearts", Orientation: "upright"},
	}
	data, err := SerializeAvailableSlots(slots)
	if err != nil {
		t.Fatalf("SerializeAvailableSlots failed: %v", err)
	}
	// Check that JSON uses the expected keys
	if data != `[{"card_id":"ace_hearts","orientation":"upright"}]` {
		t.Errorf("unexpected JSON: %s", data)
	}
}

func TestSerializeSpread_Roundtrip(t *testing.T) {
	spread := []DrawnCard{
		{
			Card:          Card{ID: "1", Name: "Test", Number: "01"},
			Orientation:   "upright",
			UserName:      "alice",
			Question:      "What?",
			SequenceIndex: 1,
		},
		{
			Card:          Card{ID: "2", Name: "Test2", Number: "02"},
			Orientation:   "reversed",
			UserName:      "bob",
			Question:      "Why?",
			SequenceIndex: 2,
		},
	}

	data, err := SerializeSpread(spread)
	if err != nil {
		t.Fatalf("SerializeSpread failed: %v", err)
	}

	got, err := DeserializeSpread(data)
	if err != nil {
		t.Fatalf("DeserializeSpread failed: %v", err)
	}

	if len(got) != len(spread) {
		t.Fatalf("got %d drawn, want %d", len(got), len(spread))
	}
	for i, s := range spread {
		if got[i].Card.ID != s.Card.ID {
			t.Errorf("drawn[%d].Card.ID = %q, want %q", i, got[i].Card.ID, s.Card.ID)
		}
		if got[i].Orientation != s.Orientation {
			t.Errorf("drawn[%d].Orientation = %q, want %q", i, got[i].Orientation, s.Orientation)
		}
		if got[i].UserName != s.UserName {
			t.Errorf("drawn[%d].UserName = %q, want %q", i, got[i].UserName, s.UserName)
		}
		if got[i].Question != s.Question {
			t.Errorf("drawn[%d].Question = %q, want %q", i, got[i].Question, s.Question)
		}
		if got[i].SequenceIndex != s.SequenceIndex {
			t.Errorf("drawn[%d].SequenceIndex = %d, want %d", i, got[i].SequenceIndex, s.SequenceIndex)
		}
	}
}

func TestSerializeSpread_NilAndEmpty(t *testing.T) {
	data, err := SerializeSpread(nil)
	if err != nil {
		t.Fatalf("SerializeSpread(nil) failed: %v", err)
	}
	if data != "[]" {
		t.Errorf("SerializeSpread(nil) = %q, want []", data)
	}

	slots, err := DeserializeSpread("")
	if err != nil {
		t.Fatalf("DeserializeSpread(\"\") failed: %v", err)
	}
	if len(slots) != 0 {
		t.Errorf("got %d, want 0", len(slots))
	}
}

func TestAvailableSlotJSONFieldsMatchSpec(t *testing.T) {
	// Spec demands: {"card_id":"...","orientation":"upright"|"reversed"}
	slots := []AvailableSlot{
		{CardID: "c1", Orientation: "upright"},
		{CardID: "c2", Orientation: "reversed"},
	}
	data, err := SerializeAvailableSlots(slots)
	if err != nil {
		t.Fatalf("SerializeAvailableSlots failed: %v", err)
	}

	// Verify key names match spec exactly
	expected := `[{"card_id":"c1","orientation":"upright"},{"card_id":"c2","orientation":"reversed"}]`
	if data != expected {
		t.Errorf("JSON mismatch.\ngot:      %s\nexpected: %s", data, expected)
	}
}
