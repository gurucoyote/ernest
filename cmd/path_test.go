package cmd

import (
	"testing"
)

func TestParseRoomPath(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		basePath string
		wantDeck string
		wantRoom string
		wantRem  string
		wantErr  bool
	}{
		{
			name:     "full path with basePath",
			path:     "/ernest/bazaarat/default/api/cards",
			basePath: "/ernest",
			wantDeck: "bazaarat",
			wantRoom: "default",
			wantRem:  "/api/cards",
		},
		{
			name:     "full path without basePath",
			path:     "/bazaarat/default/api/cards",
			basePath: "",
			wantDeck: "bazaarat",
			wantRoom: "default",
			wantRem:  "/api/cards",
		},
		{
			name:     "exact basePath with trailing slash",
			path:     "/ernest/",
			basePath: "/ernest",
			wantDeck: "",
			wantRoom: "",
			wantRem:  "/",
		},
		{
			name:     "exact basePath without trailing slash",
			path:     "/ernest",
			basePath: "/ernest",
			wantDeck: "",
			wantRoom: "",
			wantRem:  "/",
		},
		{
			name:     "root with empty basePath",
			path:     "/",
			basePath: "",
			wantDeck: "",
			wantRoom: "",
			wantRem:  "/",
		},
		{
			name:     "missing room with trailing slash",
			path:     "/ernest/bazaarat/",
			basePath: "/ernest",
			wantErr:  true,
		},
		{
			name:     "missing room without trailing slash",
			path:     "/ernest/bazaarat",
			basePath: "/ernest",
			wantErr:  true,
		},
		{
			name:     "path does not match basePath",
			path:     "/healthz",
			basePath: "/ernest",
			wantDeck: "",
			wantRoom: "",
			wantRem:  "/healthz",
		},
		{
			name:     "room path with empty basePath",
			path:     "/bazaarat/default/",
			basePath: "",
			wantDeck: "bazaarat",
			wantRoom: "default",
			wantRem:  "/",
		},
		{
			name:     "room path without trailing remaining",
			path:     "/ernest/bazaarat/default",
			basePath: "/ernest",
			wantDeck: "bazaarat",
			wantRoom: "default",
			wantRem:  "/",
		},
		{
			name:     "empty basePath missing room",
			path:     "/bazaarat/",
			basePath: "",
			wantErr:  true,
		},
		{
			name:     "empty basePath missing room no slash",
			path:     "/bazaarat",
			basePath: "",
			wantErr:  true,
		},
		{
			name:     "path without leading slash and empty basePath",
			path:     "bazaarat/default/api",
			basePath: "",
			wantDeck: "",
			wantRoom: "",
			wantRem:  "bazaarat/default/api",
		},
		{
			name:     "multiple slashes invalid",
			path:     "/ernest///api",
			basePath: "/ernest",
			wantErr:  true,
		},
		{
			name:     "basePath without leading slash",
			path:     "/ernest/bazaarat/default/api",
			basePath: "ernest",
			wantDeck: "bazaarat",
			wantRoom: "default",
			wantRem:  "/api",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deck, room, rem, err := parseRoomPath(tt.path, tt.basePath)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if deck != tt.wantDeck {
				t.Errorf("deck = %q, want %q", deck, tt.wantDeck)
			}
			if room != tt.wantRoom {
				t.Errorf("room = %q, want %q", room, tt.wantRoom)
			}
			if rem != tt.wantRem {
				t.Errorf("remaining = %q, want %q", rem, tt.wantRem)
			}
		})
	}
}
