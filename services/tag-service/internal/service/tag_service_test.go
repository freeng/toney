package service

import "testing"

func TestIsNightMessageRatioHigh(t *testing.T) {
	t.Parallel()

	if !isNightMessageRatioHigh(3, 4) {
		t.Fatal("expected high night message ratio")
	}
	if isNightMessageRatioHigh(1, 3) {
		t.Fatal("expected low night message ratio when sample size is too small")
	}
	if isNightMessageRatioHigh(1, 4) {
		t.Fatal("expected low night message ratio")
	}
}
