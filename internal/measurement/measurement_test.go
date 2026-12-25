// Copyright 2017 Google Inc. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package measurement

import (
	"math"
	"testing"

	"github.com/google/pprof/profile"
)

func TestScale(t *testing.T) {
	for _, tc := range []struct {
		value            int64
		fromUnit, toUnit string
		wantValue        float64
		wantUnit         string
	}{
		{1, "s", "ms", 1000, "ms"},
		{1, "kb", "b", 1024, "B"},
		{1, "kbyte", "b", 1024, "B"},
		{1, "kilobyte", "b", 1024, "B"},
		{1, "mb", "kb", 1024, "kB"},
		{1, "gb", "mb", 1024, "MB"},
		{1024, "gb", "tb", 1, "TB"},
		{1024, "tb", "pb", 1, "PB"},
		{2048, "mb", "auto", 2, "GB"},
		{3.1536e7, "s", "auto", 8760, "hrs"},
		{-1, "s", "ms", -1000, "ms"},
		{1, "μs", "ms", 0.001, "ms"},
		{2000, "μs", "auto", 2, "ms"},
		{1, "μS", "ns", 1000, "ns"},
		{1, "us", "μs", 1, "us"},
		{1, "foo", "count", 1, ""},
		{1, "foo", "bar", 1, "bar"},
		{2000, "count", "count", 2000, ""},
		{2000, "count", "auto", 2000, ""},
		{2000, "count", "minimum", 2000, ""},
		{8e10, "nanogcu", "petagcus", 8e-14, "P*GCU"},
		{1.5e10, "microGCU", "teraGCU", 1.5e-8, "T*GCU"},
		{3e6, "milliGCU", "gigagcu", 3e-6, "G*GCU"},
		{1000, "kilogcu", "megagcu", 1, "M*GCU"},
		{2000, "GCU", "kiloGCU", 2, "k*GCU"},
		{7, "megaGCU", "gcu", 7e6, "GCU"},
		{5, "gigagcus", "milligcu", 5e12, "m*GCU"},
		{7, "teragcus", "microGCU", 7e18, "u*GCU"},
		{1, "petaGCU", "nanogcus", 1e24, "n*GCU"},
		{100, "NanoGCU", "auto", 100, "n*GCU"},
		{5000, "nanogcu", "auto", 5, "u*GCU"},
		{3000, "MicroGCU", "auto", 3, "m*GCU"},
		{4000, "MilliGCU", "auto", 4, "GCU"},
		{4000, "GCU", "auto", 4, "k*GCU"},
		{5000, "KiloGCU", "auto", 5, "M*GCU"},
		{6000, "MegaGCU", "auto", 6, "G*GCU"},
		{7000, "GigaGCU", "auto", 7, "T*GCU"},
		{8000, "TeraGCU", "auto", 8, "P*GCU"},
		{9000, "PetaGCU", "auto", 9000, "P*GCU"},
	} {
		if gotValue, gotUnit := Scale(tc.value, tc.fromUnit, tc.toUnit); !floatEqual(gotValue, tc.wantValue) || gotUnit != tc.wantUnit {
			t.Errorf("Scale(%d, %q, %q) = (%g, %q), want (%g, %q)",
				tc.value, tc.fromUnit, tc.toUnit, gotValue, gotUnit, tc.wantValue, tc.wantUnit)
		}
	}
}

func floatEqual(a, b float64) bool {
	diff := math.Abs(a - b)
	avg := (math.Abs(a) + math.Abs(b)) / 2
	return diff/avg < 0.0001
}

func TestCommonValueType(t *testing.T) {
	for _, tc := range []struct {
		desc     string
		in       []*profile.ValueType
		wantUnit string
		wantErr  bool
	}{
		{
			desc:     "microseconds and milliseconds are compatible",
			in:       []*profile.ValueType{{Type: "cpu", Unit: "ms"}, {Type: "cpu", Unit: "μs"}},
			wantUnit: "μs",
		},
		{
			desc:     "microseconds and seconds are compatible",
			in:       []*profile.ValueType{{Type: "cpu", Unit: "μs"}, {Type: "cpu", Unit: "s"}},
			wantUnit: "μs",
		},
		{
			desc:    "time and memory units are incompatible",
			in:      []*profile.ValueType{{Type: "cpu", Unit: "μs"}, {Type: "cpu", Unit: "kb"}},
			wantErr: true,
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			got, err := CommonValueType(tc.in)
			if gotErr := err != nil; gotErr != tc.wantErr {
				t.Fatalf("CommonValueType(%v) error = %v, want error presence %v", tc.in, err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if got == nil || got.Unit != tc.wantUnit {
				t.Errorf("CommonValueType(%v) = %v, want unit %q", tc.in, got, tc.wantUnit)
			}
		})
	}
}

func TestCanonicalGCUUnits(t *testing.T) {
	for _, tc := range []struct {
		value            int64
		fromUnit, toUnit string
		wantValue        float64
		wantUnit         string
		wantLabel        string
	}{
		{5000, "nanogcu", "u*GCU", 5, "u*GCU", "5u*GCU"},
		{5000, "nanogcu", "m*GCU", 0.005, "m*GCU", "0.01m*GCU"},
		{5000000, "gcu", "M*GCU", 5, "M*GCU", "5M*GCU"},
		{1, "m*GCU", "M*GCU", 1e-9, "M*GCU", "0"},
		{1, "M*GCU", "m*GCU", 1e9, "m*GCU", "1000000000m*GCU"},
		{1, "n*GCU", "n*GCU", 1, "n*GCU", "1n*GCU"},
		{3000, "u*GCU", "m*GCU", 3, "m*GCU", "3m*GCU"},
		{2000, "k*GCU", "M*GCU", 2, "M*GCU", "2M*GCU"},
		{1000, "G*GCU", "T*GCU", 1, "T*GCU", "1T*GCU"},
		{1000, "T*GCU", "P*GCU", 1, "P*GCU", "1P*GCU"},
		// Case-insensitive unknown string must not conflate m*GCU and M*GCU.
		{5, "m*GCU", "m*gcu", 5e-3, "GCU", "0.01GCU"},
	} {
		gotVal, gotUnit := Scale(tc.value, tc.fromUnit, tc.toUnit)
		if !floatEqual(gotVal, tc.wantValue) || gotUnit != tc.wantUnit {
			t.Errorf("Scale(%d, %q, %q) = (%g, %q), want (%g, %q)",
				tc.value, tc.fromUnit, tc.toUnit, gotVal, gotUnit, tc.wantValue, tc.wantUnit)
		}
		if gotLabel := ScaledLabel(tc.value, tc.fromUnit, tc.toUnit); gotLabel != tc.wantLabel {
			t.Errorf("ScaledLabel(%d, %q, %q) = %q, want %q",
				tc.value, tc.fromUnit, tc.toUnit, gotLabel, tc.wantLabel)
		}
	}

	// Every canonical name emitted by Scale(..., "minimum") must round-trip.
	for _, ut := range UnitTypes {
		for _, u := range ut.Units {
			gotVal, gotUnit := Scale(1, u.CanonicalName, u.CanonicalName)
			if !floatEqual(gotVal, 1) || gotUnit != u.CanonicalName {
				t.Errorf("round-trip Scale(1, %q, %q) = (%g, %q), want (1, %q)",
					u.CanonicalName, u.CanonicalName, gotVal, gotUnit, u.CanonicalName)
			}
		}
	}
}
