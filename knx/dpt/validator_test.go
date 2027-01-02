// Copyright 2024 Martin Müller.
// Licensed under the MIT license which can be found in the LICENSE file.

package dpt

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Main types, or single types, which cannot send every value of their Go type. See the package comment.
var validators = []string{
	"3", "5.001", "5.003", "5.006", "7.003", "7.004", "8.001", "8.003", "8.004", "8.010", "9", "10", "11",
	"16", "17", "18", "19", "20", "21", "24", "28",
}

func TestValidators(t *testing.T) {
	for _, name := range ListSupportedTypes() {
		main, _, _ := strings.Cut(name, ".")
		want := slices.Contains(validators, main) || slices.Contains(validators, name)

		value, _ := Produce(name)
		if _, got := value.(Validator); got != want {
			t.Errorf("%s: implements Validator: %t, want %t", name, got, want)
		}
	}
}

func TestIsValid_Limits(t *testing.T) {
	nan := math.NaN()
	below := func(f float64) float64 { return math.Nextafter(f, math.Inf(-1)) }
	above := func(f float64) float64 { return math.Nextafter(f, math.Inf(1)) }

	tests := []struct {
		value Validator
		want  bool
	}{
		{DPT_5001(-0.1), false}, {DPT_5001(0), true}, {DPT_5001(100), true}, {DPT_5001(100.1), false},
		{DPT_5001(nan), false},
		{DPT_5003(-0.1), false}, {DPT_5003(0), true}, {DPT_5003(360), true}, {DPT_5003(360.1), false},
		{DPT_5003(nan), false},
		{DPT_9001(below(-273)), false}, {DPT_9001(-273), true},
		{DPT_9002(below(-671088.64)), false}, {DPT_9002(-671088.64), true},
		{DPT_9004(-0.01), false}, {DPT_9004(0), true},
		{DPT_9027(below(-459.6)), false}, {DPT_9027(-459.6), true},
		{DPT_9029(670433.28), true}, {DPT_9029(above(670433.28)), false}, {DPT_9029(670760), false},
		{DPT_9031(-0.01), false}, {DPT_9031(0), true},
		{DPT_9001(nan), false}, {DPT_9001(math.Inf(1)), false}, {DPT_9002(math.Inf(-1)), false},
	}

	for _, test := range tests {
		if got := test.value.IsValid(); got != test.want {
			t.Errorf("%T(%v): got %t, want %t", test.value, test.value, got, test.want)
		}
	}
}

// Every registered type must name its source.
func TestReferences(t *testing.T) {
	files, err := filepath.Glob("types_*.go")
	if err != nil {
		t.Fatal(err)
	}

	pattern := regexp.MustCompile(`// DPT_\d+ represents DPT ([\d.]+\d)[^\n]*\n` +
		`// Reference: (?:03_07_02, \d+(?:\.\d+)+, page \d+\.|KNX master data\.)`)
	found := make(map[string]bool)

	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		for _, match := range pattern.FindAllSubmatch(source, -1) {
			found[string(match[1])] = true
		}
	}

	for _, name := range ListSupportedTypes() {
		if !found[name] {
			t.Errorf("%s: there is no reference", name)
		}
	}
}
