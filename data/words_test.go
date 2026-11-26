package words

import "testing"

func TestCount(t *testing.T) {
	if Count() < 1000 {
		t.Errorf("Count() = %d, want at least 1000", Count())
	}
}

func TestPick(t *testing.T) {
	if got := Pick(0); got != nil {
		t.Errorf("Pick(0) = %v, want nil", got)
	}
	got := Pick(5)
	if len(got) != 5 {
		t.Fatalf("Pick(5) returned %d words", len(got))
	}
	for _, w := range got {
		if w == "" {
			t.Error("empty word in result")
		}
	}
}
