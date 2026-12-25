// Copyright 2018 Google Inc. All Rights Reserved.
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

package profile

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"

	"github.com/google/pprof/internal/proftest"
)

func TestMapMapping(t *testing.T) {
	pm := &profileMerger{
		p:            &Profile{},
		mappings:     make(map[mappingKey]*Mapping),
		mappingsByID: make(map[uint64]mapInfo),
	}
	for _, tc := range []struct {
		desc       string
		m1         Mapping
		m2         Mapping
		wantMerged bool
	}{
		{
			desc: "same file name",
			m1: Mapping{
				ID:   1,
				File: "test-file-1",
			},
			m2: Mapping{
				ID:   2,
				File: "test-file-1",
			},
			wantMerged: true,
		},
		{
			desc: "same build ID",
			m1: Mapping{
				ID:      3,
				BuildID: "test-build-id-1",
			},
			m2: Mapping{
				ID:      4,
				BuildID: "test-build-id-1",
			},
			wantMerged: true,
		},
		{
			desc: "same fake mapping",
			m1: Mapping{
				ID: 5,
			},
			m2: Mapping{
				ID: 6,
			},
			wantMerged: true,
		},
		{
			desc: "different start",
			m1: Mapping{
				ID:      7,
				Start:   0x1000,
				Limit:   0x2000,
				BuildID: "test-build-id-2",
			},
			m2: Mapping{
				ID:      8,
				Start:   0x3000,
				Limit:   0x4000,
				BuildID: "test-build-id-2",
			},
			wantMerged: true,
		},
		{
			desc: "different file name",
			m1: Mapping{
				ID:   9,
				File: "test-file-2",
			},
			m2: Mapping{
				ID:   10,
				File: "test-file-3",
			},
		},
		{
			desc: "different build id",
			m1: Mapping{
				ID:      11,
				BuildID: "test-build-id-3",
			},
			m2: Mapping{
				ID:      12,
				BuildID: "test-build-id-4",
			},
		},
		{
			desc: "different size",
			m1: Mapping{
				ID:      13,
				Start:   0x1000,
				Limit:   0x3000,
				BuildID: "test-build-id-5",
			},
			m2: Mapping{
				ID:      14,
				Start:   0x1000,
				Limit:   0x5000,
				BuildID: "test-build-id-5",
			},
		},
		{
			desc: "different offset",
			m1: Mapping{
				ID:      15,
				Offset:  1,
				BuildID: "test-build-id-6",
			},
			m2: Mapping{
				ID:      16,
				Offset:  2,
				BuildID: "test-build-id-6",
			},
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			info1 := pm.mapMapping(&tc.m1)
			info2 := pm.mapMapping(&tc.m2)
			gotM1, gotM2 := *info1.m, *info2.m

			wantM1 := tc.m1
			wantM1.ID = gotM1.ID
			if gotM1 != wantM1 {
				t.Errorf("first mapping got %v, want %v", gotM1, wantM1)
			}

			if tc.wantMerged {
				if gotM1 != gotM2 {
					t.Errorf("first mapping got %v, second mapping got %v, want equal", gotM1, gotM2)
				}
				if info1.offset != 0 {
					t.Errorf("first mapping info got offset %d, want 0", info1.offset)
				}
				if wantOffset := int64(tc.m1.Start) - int64(tc.m2.Start); wantOffset != info2.offset {
					t.Errorf("second mapping info got offset %d, want %d", info2.offset, wantOffset)
				}
			} else {
				if gotM1.ID == gotM2.ID {
					t.Errorf("first mapping got %v, second mapping got %v, want different IDs", gotM1, gotM2)
				}
				wantM2 := tc.m2
				wantM2.ID = gotM2.ID
				if gotM2 != wantM2 {
					t.Errorf("second mapping got %v, want %v", gotM2, wantM2)
				}
			}
		})
	}
}

func TestLocationIDMap(t *testing.T) {
	ids := []uint64{1, 2, 5, 9, 10, 11, 100, 1000, 1000000}
	missing := []uint64{3, 4, 200}

	// Populate the map,.
	idmap := makeLocationIDMap(10)
	for _, id := range ids {
		loc := &Location{ID: id}
		idmap.set(id, loc)
	}

	// Check ids that should be present in the map.
	for _, id := range ids {
		loc := idmap.get(id)
		if loc == nil {
			t.Errorf("No location found for %d", id)
		} else if loc.ID != id {
			t.Errorf("Wrong location %d found for %d", loc.ID, id)
		}
	}

	// Check ids that should not be present in the map.
	for _, id := range missing {
		loc := idmap.get(id)
		if loc != nil {
			t.Errorf("Unexpected location %d found for %d", loc.ID, id)
		}
	}
}

func TestMergePreservesInlineFrameColumns(t *testing.T) {
	profileWithColumn := func(column int64) *Profile {
		functions := []*Function{
			{ID: 1, Name: "foo", Filename: "x.go"},
			{ID: 2, Name: "bar", Filename: "x.go"},
		}
		location := &Location{
			ID:      1,
			Address: 0x1000,
			Line: []Line{
				{Function: functions[0], Line: 10, Column: column},
				{Function: functions[1], Line: 20, Column: 7},
			},
		}
		return &Profile{
			PeriodType: &ValueType{Type: "cpu", Unit: "nanoseconds"},
			SampleType: []*ValueType{{Type: "samples", Unit: "count"}},
			Sample:     []*Sample{{Location: []*Location{location}, Value: []int64{1}}},
			Location:   []*Location{location},
			Function:   functions,
		}
	}

	merged, err := Merge([]*Profile{profileWithColumn(3), profileWithColumn(9)})
	if err != nil {
		t.Fatalf("Merge() failed: %v", err)
	}
	if got, want := len(merged.Location), 2; got != want {
		t.Fatalf("Merge() produced %d locations, want %d", got, want)
	}
}

func BenchmarkMerge(b *testing.B) {
	data := proftest.LargeProfile(b)
	for n := 1; n <= 2; n++ { // Merge either 1 or 2 instances.
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			list := make([]*Profile, n)
			for i := 0; i < n; i++ {
				prof, err := Parse(bytes.NewBuffer(data))
				if err != nil {
					b.Fatal(err)
				}
				list[i] = prof
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, err := Merge(list)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestCompatibilizeSampleTypes(t *testing.T) {
	for _, tc := range []struct {
		desc      string
		ps        []*Profile
		want      []*Profile
		wantError bool
	}{
		{
			desc: "drop first sample types",
			ps: []*Profile{
				{
					DefaultSampleType: "delete1",
					SampleType: []*ValueType{
						{Type: "delete1", Unit: "Unit1"},
						{Type: "delete2", Unit: "Unit2"},
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3, 4, 5}},
						{Value: []int64{10, 20, 30, 40, 50}},
					},
				},
				{
					DefaultSampleType: "keep1",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3}},
						{Value: []int64{10, 20, 30}},
					},
				},
			},
			want: []*Profile{
				{
					DefaultSampleType: "keep1",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{3, 4, 5}},
						{Value: []int64{30, 40, 50}},
					},
				},
				{
					DefaultSampleType: "keep1",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3}},
						{Value: []int64{10, 20, 30}},
					},
				},
			},
		},
		{
			desc: "drop last sample types",
			ps: []*Profile{
				{
					DefaultSampleType: "delete2",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
						{Type: "delete1", Unit: "Unit1"},
						{Type: "delete2", Unit: "Unit2"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3, 4, 5}},
						{Value: []int64{10, 20, 30, 40, 50}},
					},
				},
				{
					DefaultSampleType: "keep2",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3}},
						{Value: []int64{10, 20, 30}},
					},
				},
			},
			want: []*Profile{
				{
					DefaultSampleType: "keep1",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3}},
						{Value: []int64{10, 20, 30}},
					},
				},
				{
					DefaultSampleType: "keep2",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3}},
						{Value: []int64{10, 20, 30}},
					},
				},
			},
		},
		{
			desc: "drop sample types and reorder",
			ps: []*Profile{
				{
					DefaultSampleType: "keep3",
					SampleType: []*ValueType{
						{Type: "delete1", Unit: "Unit1"},
						{Type: "keep1", Unit: "Unit3"},
						{Type: "delete2", Unit: "Unit2"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3, 4, 5}},
						{Value: []int64{10, 20, 30, 40, 50}},
					},
				},
				{
					DefaultSampleType: "keep2",
					SampleType: []*ValueType{
						{Type: "keep3", Unit: "Unit5"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep1", Unit: "Unit3"},
					},
					Sample: []*Sample{
						{Value: []int64{1, 2, 3}},
						{Value: []int64{10, 20, 30}},
					},
				},
			},
			want: []*Profile{
				{
					DefaultSampleType: "keep3",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{2, 4, 5}},
						{Value: []int64{20, 40, 50}},
					},
				},
				{
					DefaultSampleType: "keep2",
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit3"},
						{Type: "keep2", Unit: "Unit4"},
						{Type: "keep3", Unit: "Unit5"},
					},
					Sample: []*Sample{
						{Value: []int64{3, 2, 1}},
						{Value: []int64{30, 20, 10}},
					},
				},
			},
		},
		{
			desc: "empty common types",
			ps: []*Profile{
				{
					SampleType: []*ValueType{
						{Type: "keep1", Unit: "Unit1"},
						{Type: "keep2", Unit: "Unit2"},
						{Type: "keep3", Unit: "Unit3"},
					},
				},
				{
					SampleType: []*ValueType{
						{Type: "keep4", Unit: "Unit4"},
						{Type: "keep5", Unit: "Unit5"},
					},
				},
			},
			wantError: true,
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			err := CompatibilizeSampleTypes(tc.ps)
			if (err != nil) != tc.wantError {
				t.Fatalf("CompatibilizeSampleTypes() returned error: %v, want any error=%t", err, tc.wantError)
			}
			if err != nil {
				return
			}
			for i := 0; i < len(tc.want); i++ {
				gotStr := tc.ps[i].String()
				wantStr := tc.want[i].String()
				if gotStr != wantStr {
					d, err := proftest.Diff([]byte(wantStr), []byte(gotStr))
					if err != nil {
						t.Fatalf("failed to get diff: %v", err)
					}
					t.Errorf("CompatibilizeSampleTypes(): profile[%d] got diff (-want +got)\n%s", i, string(d))
				}
			}
		})
	}
}

func TestDocURLMerge(t *testing.T) {
	const url1 = "http://example.com/url1"
	const url2 = "http://example.com/url2"
	type testCase struct {
		name     string
		profiles []*Profile
		want     string
	}
	profile := func(url string) *Profile {
		return &Profile{
			PeriodType: &ValueType{Type: "cpu", Unit: "seconds"},
			DocURL:     url,
		}
	}
	for _, test := range []testCase{
		{
			name: "nolinks",
			profiles: []*Profile{
				profile(""),
				profile(""),
			},
			want: "",
		},
		{
			name: "single",
			profiles: []*Profile{
				profile(url1),
			},
			want: url1,
		},
		{
			name: "mix",
			profiles: []*Profile{
				profile(""),
				profile(url1),
			},
			want: url1,
		},
		{
			name: "different",
			profiles: []*Profile{
				profile(url1),
				profile(url2),
			},
			want: url1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			merged, err := combineHeaders(test.profiles)
			if err != nil {
				t.Fatal(err)
			}
			got := merged.DocURL
			if !reflect.DeepEqual(test.want, got) {
				t.Errorf("unexpected links; want: %#v, got: %#v", test.want, got)
			}
		})
	}
}

func TestMergeNilPeriodType(t *testing.T) {
	mk := func(pt *ValueType) *Profile {
		fn := &Function{ID: 1, Name: "f"}
		loc := &Location{ID: 1, Line: []Line{{Function: fn, Line: 1}}}
		return &Profile{
			SampleType: []*ValueType{{Type: "cpu", Unit: "nanoseconds"}},
			PeriodType: pt,
			Function:   []*Function{fn},
			Location:   []*Location{loc},
			Sample:     []*Sample{{Location: []*Location{loc}, Value: []int64{10}}},
		}
	}

	cpuPT := &ValueType{Type: "cpu", Unit: "nanoseconds"}
	memPT := &ValueType{Type: "space", Unit: "bytes"}
	emptyPT := &ValueType{}

	for _, tc := range []struct {
		name    string
		pt1     *ValueType
		pt2     *ValueType
		wantErr bool
	}{
		{"both nil", nil, nil, false},
		{"first nil second empty", nil, emptyPT, false},
		{"first empty second nil", emptyPT, nil, false},
		{"first nil second non-empty", nil, cpuPT, true},
		{"first non-empty second nil", cpuPT, nil, true},
		{"equivalent non-empty", cpuPT, &ValueType{Type: "cpu", Unit: "nanoseconds"}, false},
		{"incompatible non-empty", cpuPT, memPT, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p1, p2 := mk(tc.pt1), mk(tc.pt2)
			if err := p1.CheckValid(); err != nil {
				t.Fatalf("p1 invalid: %v", err)
			}
			if err := p2.CheckValid(); err != nil {
				t.Fatalf("p2 invalid: %v", err)
			}
			merged, err := Merge([]*Profile{p1, p2})
			if (err != nil) != tc.wantErr {
				t.Fatalf("Merge() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr {
				if err := merged.CheckValid(); err != nil {
					t.Errorf("merged profile invalid: %v", err)
				}
				if got := merged.Sample[0].Value[0]; got != 20 {
					t.Errorf("merged sample value = %d, want 20", got)
				}
			}
		})
	}

	t.Run("nil SampleType entry is rejected without panicking", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			st1  []*ValueType
			st2  []*ValueType
		}{
			{"both nil entries", []*ValueType{nil}, []*ValueType{nil}},
			{"nil vs empty ValueType", []*ValueType{nil}, []*ValueType{{}}},
			{"empty ValueType vs nil", []*ValueType{{}}, []*ValueType{nil}},
			{"nil vs non-empty ValueType", []*ValueType{nil}, []*ValueType{{Type: "cpu", Unit: "nanoseconds"}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				p1 := &Profile{SampleType: tc.st1, PeriodType: cpuPT}
				p2 := &Profile{SampleType: tc.st2, PeriodType: cpuPT}
				if _, err := Merge([]*Profile{p1, p2}); err == nil {
					t.Errorf("Merge with nil SampleType succeeded, want incompatibility error")
				}
			})
		}
	})

	t.Run("nil PeriodType merges with round-tripped profile", func(t *testing.T) {
		p1 := mk(nil)
		var buf bytes.Buffer
		if err := p1.Write(&buf); err != nil {
			t.Fatalf("Write failed: %v", err)
		}
		p2, err := ParseData(buf.Bytes())
		if err != nil {
			t.Fatalf("ParseData failed: %v", err)
		}
		if _, err := Merge([]*Profile{p1, p2}); err != nil {
			t.Fatalf("Merge(nil PeriodType, round-tripped) failed: %v", err)
		}
	})
}
