package main

import "testing"

func TestMeterFill(t *testing.T) {
	tests := []struct {
		speed float64
		want  int
	}{
		{0, 0},
		{50, 10},
		{87.6, 18},
		{100, 20},
		{250, 20},
		{-5, 0},
	}
	for _, tt := range tests {
		if got := meterFill(tt.speed, 20); got != tt.want {
			t.Errorf("meterFill(%v, 20) = %d, want %d", tt.speed, got, tt.want)
		}
	}
}
