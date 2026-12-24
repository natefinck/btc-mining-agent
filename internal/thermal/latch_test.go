package thermal

import (
	"os"
	"testing"
)

func TestPersistentShutdown(t *testing.T) {
	dir := t.TempDir()
	if err := Record(dir, 75, 75); err != nil {
		t.Fatal(err)
	}
	if err := Record(dir, 76, 75); err == nil {
		t.Fatal("overwrote an existing latch")
	}
	hot, cool := 75.0, 60.0
	for _, temp := range []*float64{nil, &hot} {
		if err := Reset(dir, temp, 75); err == nil {
			t.Fatal("reset allowed without a cool reading")
		}
	}
	if Latched(dir) == nil {
		t.Fatal("shutdown was not retained")
	}
	if err := Reset(dir, &cool, 75); err != nil || Latched(dir) != nil {
		t.Fatalf("reset failed: %v", err)
	}
	if err := os.WriteFile(latchPath(dir), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	if Latched(dir) == nil || Reset(dir, &cool, 75) == nil {
		t.Fatal("partial latch must block startup")
	}
}
