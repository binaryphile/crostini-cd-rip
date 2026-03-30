package musicbrainz

import "testing"

func TestMatchDiscByTrackCount(t *testing.T) {
	tests := []struct {
		name        string
		discCount   int
		discTracks  []int // track counts per disc
		rippedCount int
		want        int
	}{
		{
			name:        "single disc",
			discCount:   1,
			discTracks:  []int{12},
			rippedCount: 12,
			want:        1,
		},
		{
			name:        "multi-disc unique match second",
			discCount:   2,
			discTracks:  []int{15, 12},
			rippedCount: 12,
			want:        2,
		},
		{
			name:        "multi-disc unique match first",
			discCount:   2,
			discTracks:  []int{12, 15},
			rippedCount: 12,
			want:        1,
		},
		{
			name:        "ambiguous same count",
			discCount:   2,
			discTracks:  []int{12, 12},
			rippedCount: 12,
			want:        0,
		},
		{
			name:        "no match",
			discCount:   2,
			discTracks:  []int{10, 15},
			rippedCount: 12,
			want:        0,
		},
		{
			name:        "three discs match middle",
			discCount:   3,
			discTracks:  []int{10, 12, 8},
			rippedCount: 12,
			want:        2,
		},
		{
			name:        "empty discs",
			discCount:   1,
			discTracks:  []int{},
			rippedCount: 12,
			want:        0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			release := Release{DiscCount: tt.discCount}
			for i, trackCount := range tt.discTracks {
				release.Discs = append(release.Discs, Disc{
					Num:    i + 1,
					Tracks: makeTracks(trackCount),
				})
			}

			got := MatchDiscByTrackCount(release, tt.rippedCount)

			if got != tt.want {
				t.Errorf("MatchDiscByTrackCount() = %d, want %d", got, tt.want)
			}
		})
	}
}

// makeTracks creates n empty tracks for testing.
func makeTracks(n int) []Track {
	tracks := make([]Track, n)
	for i := 0; i < n; i++ {
		tracks[i] = Track{Num: i + 1, Title: "Track"}
	}
	return tracks
}

// Benchmarks

func BenchmarkMatchDiscByTrackCount_SingleDisc(b *testing.B) {
	release := Release{
		DiscCount: 1,
		Discs: []Disc{
			{Num: 1, Tracks: makeTracks(12)},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = MatchDiscByTrackCount(release, 12)
	}
}

func BenchmarkMatchDiscByTrackCount_MultiDisc(b *testing.B) {
	release := Release{
		DiscCount: 3,
		Discs: []Disc{
			{Num: 1, Tracks: makeTracks(15)},
			{Num: 2, Tracks: makeTracks(12)},
			{Num: 3, Tracks: makeTracks(10)},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = MatchDiscByTrackCount(release, 12)
	}
}
