package main

import (
	"strings"
	"testing"
)

func TestSpeedFrac(t *testing.T) {
	tests := []struct {
		speed, max, want float64
	}{
		{0, 100, 0},
		{50, 100, 0.5},
		{100, 100, 1},
		{250, 100, 1},
		{-5, 100, 0},
	}
	for _, tt := range tests {
		if got := speedFrac(tt.speed, tt.max); got != tt.want {
			t.Errorf("speedFrac(%v, %v) = %v, want %v", tt.speed, tt.max, got, tt.want)
		}
	}
}

func TestGaugeScale(t *testing.T) {
	tests := []struct {
		maxMbps, want float64
	}{
		{0, 10},
		{9.9, 10},
		{12.5, 25},
		{87.6, 100},
		{148.9, 250},
		{458.9, 500},
		{12000, 25000},
	}
	for _, tt := range tests {
		if got := gaugeScale(tt.maxMbps); got != tt.want {
			t.Errorf("gaugeScale(%v) = %v, want %v", tt.maxMbps, got, tt.want)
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
