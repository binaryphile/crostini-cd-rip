package musicbrainz

// MatchDiscByTrackCount attempts to determine which disc was ripped
// by matching the ripped track count against per-disc track counts.
//
// Returns:
//   - Disc number (1-indexed) if exactly one disc matches
//   - 0 if ambiguous (multiple discs match) or no match found
//
// Note: Uses value semantics despite Release being 144 bytes. Benchmarking showed
// <2ns difference vs pointer, and this runs once per encode (not hot path).
func MatchDiscByTrackCount(release Release, rippedTrackCount int) int {
	// No disc info available
	if len(release.Discs) == 0 {
		return 0
	}

	// Single disc is trivial
	if release.DiscCount == 1 {
		return 1
	}

	// Multi-disc: find discs with matching track count
	var matches []int
	for _, disc := range release.Discs {
		if len(disc.Tracks) == rippedTrackCount {
			matches = append(matches, disc.Num)
		}
	}

	// Exactly one match = confident result
	if len(matches) == 1 {
		return matches[0]
	}

	// Ambiguous (multiple matches) or no match
	return 0
}
