package main

import (
	"strings"
	"testing"
)

func TestSpeedFrac(t *testing.T) {
	tests := []struct {
		speed float64
		want  float64
	}{
		{0, 0},
		{50, 0.5},
		{100, 1},
		{250, 1},
		{-5, 0},
	}
	for _, tt := range tests {
		if got := speedFrac(tt.speed); got != tt.want {
			t.Errorf("speedFrac(%v) = %v, want %v", tt.speed, got, tt.want)
		}
	}
}

func TestRenderGauge(t *testing.T) {
	out := renderGauge("Download", 50, 60, nil)
	if !strings.Contains(out, "Download") {
		t.Error("missing label")
	}
	if !strings.Contains(out, "50.0") || !strings.Contains(out, "Mbps") {
		t.Error("missing speed readout")
	}
	if lines := strings.Count(out, "\n") + 1; lines != gaugeH+3 {
		t.Errorf("gauge has %d lines, want %d", lines, gaugeH+3)
	}
}
