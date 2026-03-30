# crostini-cd-rip Design Document

## Part 1: Current Architecture

### 1.1 System Overview

Two-binary architecture for ripping CDs on ChromeOS/Crostini:

```
cd-rip       USB CD → WAV extraction via SCSI
    │
    ▼
cd-encode    MusicBrainz lookup → lame → ID3 tags → ~/Music
```

**Boundary**: USB CD drive → organized MP3 files in ~/Music

**Codebase**: ~3K LOC Go

### 1.2 Package Structure

```
cmd/
├── cd-rip/main.go        CLI entry point for USB ripping
└── cd-encode/main.go     CLI entry point for encoding

internal/
├── scsi/                 USB/SCSI protocol layer
│   ├── device.go         USB device management (285 LOC)
│   ├── protocol.go       Mass Storage Bulk-Only protocol (83 LOC)
│   └── commands.go       SCSI command builders (97 LOC)
├── cdda/                 CD audio (pure functions)
│   ├── toc.go            Table of contents parsing (104 LOC)
│   ├── discid.go         MusicBrainz disc ID calculation (62 LOC)
│   └── wav.go            WAV file generation (60 LOC)
├── encode/               MP3 encoding & ID3 tagging
│   ├── lame.go           LAME encoder wrapper (80 LOC)
│   ├── tag.go            ID3v2.4 tag builder (138 LOC)
│   └── naming.go         Filename generation & sanitization (144 LOC)
└── musicbrainz/          Metadata API client
    ├── lookup.go         MusicBrainz API queries (219 LOC)
    └── coverart.go       Cover Art Archive fetcher (56 LOC)
```

### 1.3 Data Flow

**cd-rip flow:**
```
┌─────────────┐    ┌─────────────┐    ┌─────────────┐    ┌─────────────┐
│  USB CD     │    │   scsi/     │    │   cdda/     │    │  Output     │
│  Drive      │───▶│  device.go  │───▶│  toc.go     │───▶│  Files      │
└─────────────┘    └─────────────┘    └─────────────┘    └─────────────┘
                         │                  │                  │
                   OpenDevice()        ParseTOC()         /tmp/cd-rip/
                   ReadTOCRaw()        CalculateDiscID()  ├── track01.wav
                   ReadCDFrames()      WriteWAV()         ├── track02.wav
                                                          ├── discid.txt
                                                          └── toc.json
```

**cd-encode flow:**
```
┌─────────────┐    ┌─────────────┐    ┌─────────────┐    ┌─────────────┐
│  Metadata   │    │   encode/   │    │   lame      │    │  Output     │
│  Source     │───▶│  naming.go  │───▶│  (external) │───▶│  ~/Music/   │
└─────────────┘    │  tag.go     │    └─────────────┘    └─────────────┘
      │            └─────────────┘           │
      │                  │                   │
 ┌────┴────┐       GenerateFilename()   WAV → MP3
 │         │       BuildTags()          VBR quality
 ▼         ▼       Apply() [ID3v2.4]
MusicBrainz  JSON
(--metadata)
```

### 1.4 Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| **SCSI bypass** | Crostini lacks sr_mod kernel driver; communicate directly via gousb/libusb |
| **Pure functions** | cdda package has no side effects (testable, composable) |
| **Functional core, imperative shell** | encode package separates logic (BuildTags) from I/O (Apply) |
| **External lame** | Shell out to lame binary (simpler than CGO bindings) |
| **Two binaries** | Separation of concerns: ripping vs encoding are independent operations |

### 1.5 Data Structures

**musicbrainz.Release** (`internal/musicbrainz/lookup.go:14-26`)
```go
type Release struct {
    MBID        string   // MusicBrainz ID
    Title       string   // Album title
    Artist      string   // Album artist ("Various Artists" for compilations)
    Year        int      // Release year
    Country     string   // Country code
    TrackCount  int      // Total tracks
    DiscCount   int      // Number of discs
    Tracks      []Track  // Track list (flat, all discs)
    Discs       []Disc   // Per-disc track grouping
    Compilation bool     // True if artist == "Various Artists"
}
```

**musicbrainz.Track** (`internal/musicbrainz/lookup.go:27-32`)
```go
type Track struct {
    Num     int    // Track position (1-based)
    Title   string // Track title
    Artist  string // Track artist (for compilations)
    DiscNum int    // Which disc this track belongs to (1-indexed)
}
```

**musicbrainz.Disc** (`internal/musicbrainz/lookup.go:34-37`)
```go
type Disc struct {
    Num    int     // Disc number (1-indexed)
    Tracks []Track // Tracks on this disc
}
```

**encode.TrackMeta** (`internal/encode/tag.go:11-25`)
```go
type TrackMeta struct {
    Artist       string
    AlbumArtist  string
    Album        string
    Title        string
    TrackNum     int
    TrackTotal   int
    DiscNum      int
    DiscTotal    int
    Year         int
    Genre        string
    Compilation  bool
    CoverArt     []byte
    CoverArtMIME string
}
```

---

## Part 2: UC4 Implementation Design (`--metadata`)

**Status**: Implemented

### 2.1 Feature Summary

When MusicBrainz lookup fails (no match or too many ambiguous matches), user provides metadata as JSON file extracted by LLM from Discogs or other source.

**CLI**: `cd-encode --metadata /tmp/metadata.json /tmp/cd-rip`

See [metadata-format.md](metadata-format.md) for JSON schema and extraction instructions.

### 2.2 JSON Schema

```json
{
  "artist": "string (required)",
  "album": "string (required)",
  "year": "string (optional)",
  "genre": "string (optional)",
  "disc": "int (optional)",
  "totalDiscs": "int (optional)",
  "totalTracks": "int (optional)",
  "coverArt": "string path (optional)",
  "tracks": [
    {"num": 1, "title": "string", "artist": "string (optional)"}
  ]
}
```

### 2.3 Implementation Approach

**New `internal/metadata/` package** with:
- `Album` struct matching JSON schema
- `ParseJSON(path)` - read and unmarshal JSON file
- `ToRelease()` - convert to `musicbrainz.Release` for existing pipeline
- `Validate(wavCount)` - check required fields and track count
- `LoadCoverArt()` - read cover image file

### 2.4 Field Mapping

```
JSON Field        →  Target
─────────────────────────────────────────────────
artist            →  Release.Artist
album             →  Release.Title
year (string)     →  Release.Year (int, parsed)
disc              →  filename (CDN prefix)
totalDiscs        →  Release.DiscCount
totalTracks       →  Release.TrackCount
tracks[].num      →  Release.Tracks[].Num
tracks[].title    →  Release.Tracks[].Title
tracks[].artist   →  Release.Tracks[].Artist
coverArt          →  LoadCoverArt() → TrackMeta.CoverArt
genre             →  TrackMeta.Genre (direct, not via Release)
─────────────────────────────────────────────────
Derived:
Compilation       →  true if Artist == "Various Artists"
```

### 2.5 Error Handling

| Error Condition | Response |
|-----------------|----------|
| JSON file not found | Fatal: exit with error message |
| JSON parse error | Fatal: show error details |
| Missing required field | Fatal: list missing fields |
| Track count mismatch | Warning + prompt to continue |
| Track numbers not sequential | Warning (proceed anyway) |
| Compilation without track artists | Warning per track |
| Cover art file not found | Warning: proceed without cover |
| Cover art not JPEG/PNG | Warning: skip cover art |

### 2.6 Code Sketches

**Album struct** (`internal/metadata/metadata.go`):
```go
type Album struct {
    Artist     string  `json:"artist"`
    AlbumTitle string  `json:"album"`
    Year       string  `json:"year"`
    Genre      string  `json:"genre"`
    Disc       int     `json:"disc"`
    TotalDiscs int     `json:"totalDiscs"`
    TotalTracks int    `json:"totalTracks"`
    CoverArt   string  `json:"coverArt"`
    Tracks     []Track `json:"tracks"`
}

type Track struct {
    Num    int    `json:"num"`
    Title  string `json:"title"`
    Artist string `json:"artist"`
}
```

**ParseJSON()** - Read and unmarshal JSON file:
```go
func ParseJSON(path string) (*Album, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, fmt.Errorf("read metadata: %w", err)
    }
    var album Album
    if err := json.Unmarshal(data, &album); err != nil {
        return nil, fmt.Errorf("parse metadata: %w", err)
    }
    return &album, nil
}
```

**ToRelease()** - Convert JSON Album to musicbrainz.Release (uses FluentFP):
```go
import "github.com/binaryphile/fluentfp/slice"

func (a *Album) ToRelease() *musicbrainz.Release {
    year, _ := strconv.Atoi(a.Year)  // ignore error, default 0

    // slice.MapTo[R](input).To(fn) maps []Track → []musicbrainz.Track
    tracks := slice.MapTo[musicbrainz.Track](a.Tracks).To(func(t Track) musicbrainz.Track {
        return musicbrainz.Track{
            Num:    t.Num,
            Title:  t.Title,
            Artist: t.Artist,
        }
    })

    return &musicbrainz.Release{
        Title:       a.AlbumTitle,
        Artist:      a.Artist,
        Year:        year,
        TrackCount:  len(a.Tracks),
        DiscCount:   a.TotalDiscs,
        Tracks:      tracks,
        Compilation: a.Artist == "Various Artists",
    }
}
```

**Validate()** - Check required fields and track count:
```go
func (a *Album) Validate(wavCount int) []error {
    var errs []error
    if a.Artist == "" {
        errs = append(errs, errors.New("missing required field: artist"))
    }
    if a.AlbumTitle == "" {
        errs = append(errs, errors.New("missing required field: album"))
    }
    if len(a.Tracks) == 0 {
        errs = append(errs, errors.New("missing required field: tracks"))
    }
    if len(a.Tracks) != wavCount {
        errs = append(errs, fmt.Errorf("track count mismatch: JSON has %d, found %d WAV files",
            len(a.Tracks), wavCount))
    }
    if a.Artist == "Various Artists" {
        for i, t := range a.Tracks {
            if t.Artist == "" {
                errs = append(errs, fmt.Errorf("track %d missing artist (required for compilations)", i+1))
            }
        }
    }
    return errs
}
```

**LoadCoverArt()** - Read cover image file:
```go
func (a *Album) LoadCoverArt() ([]byte, string, error) {
    if a.CoverArt == "" {
        return nil, "", nil  // No cover art specified
    }
    data, err := os.ReadFile(a.CoverArt)
    if err != nil {
        return nil, "", fmt.Errorf("cover art: %w", err)
    }
    mime := detectMIME(a.CoverArt)
    return data, mime, nil
}

func detectMIME(path string) string {
    ext := strings.ToLower(filepath.Ext(path))
    switch ext {
    case ".jpg", ".jpeg":
        return "image/jpeg"
    case ".png":
        return "image/png"
    default:
        return "image/jpeg"  // fallback
    }
}
```

### 2.7 Files Created/Modified

| File | Status |
|------|--------|
| `cmd/cd-encode/main.go` | ✓ Added `--metadata` and `--strict` flags |
| `internal/metadata/metadata.go` | ✓ Created (120 LOC) |
| `internal/metadata/metadata_test.go` | ✓ Created (17 tests) |
| `internal/metadata/testdata/` | ✓ Created (5 JSON files, 2 images) |

### 2.7 Testing Strategy

**Unit Tests**:
- `TestParseJSON_StandardAlbum` - Parse valid JSON
- `TestParseJSON_Compilation` - Various Artists with track artists
- `TestParseJSON_MultiDisc` - disc/totalDiscs fields
- `TestParseJSON_MissingRequired` - Error cases
- `TestToRelease_FieldMapping` - Verify mapping
- `TestValidate_TrackCountMismatch` - Warning behavior
- `TestLoadCoverArt_*` - JPEG, PNG, not found, empty

**Test Data** (`internal/metadata/testdata/`):
- `standard_album.json`, `compilation.json`, `multi_disc.json`
- `missing_artist.json`, `malformed.json`
- `cover.jpg`, `cover.png`

---

## Part 3: UC6 Implementation Design (Multi-Disc Albums)

**Status**: Implemented

### 3.1 Feature Summary

Auto-detect which disc was ripped by matching track count against MusicBrainz per-disc info. Write TPOS (disc number) ID3 tag for proper player sorting.

**CLI**: `cd-encode --disc 2 /tmp/cd-rip` (override auto-detect)

### 3.2 Disc Matching Flow

```mermaid
flowchart TD
    A[GetReleaseTracks] --> B{DiscCount?}
    B -->|1| C[discNum = 1]
    B -->|>1| D[MatchDiscByTrackCount]

    D --> E{Match ripped count<br/>against each disc}
    E --> F{Matches found?}

    F -->|0 matches| G[discNum = 0<br/>Warning: no match]
    F -->|1 match| H[discNum = matched disc]
    F -->|>1 matches| I[discNum = 0<br/>Warning: ambiguous]

    G --> J{--disc flag?}
    I --> J
    H --> K[Use auto-detected]

    J -->|Yes| L[Use --disc value]
    J -->|No| M[Prompt user]

    K --> N[Write TPOS tag]
    L --> N
    M --> N
```

### 3.3 Implementation Approach

**Pure function for matching** (`internal/musicbrainz/disc_match.go`):
```go
// MatchDiscByTrackCount attempts to determine which disc was ripped
// by matching the ripped track count against per-disc track counts.
//
// Returns:
//   - Disc number (1-indexed) if exactly one disc matches
//   - 0 if ambiguous (multiple discs match) or no match found
//
// Note: Uses value semantics despite Release being 144 bytes. Benchmarking showed
// <2ns difference vs pointer, and this runs once per encode (not hot path).
func MatchDiscByTrackCount(release Release, rippedTrackCount int) int
```

**Design decisions:**
| Decision | Rationale |
|----------|-----------|
| Value semantics | Benchmarked: 21.97ns (value) vs 20.25ns (pointer) - negligible for cold path |
| Return 0 for ambiguous | Caller decides how to handle (warn, prompt, use --disc) |
| No error return | Ambiguity isn't an error - it's valid state requiring user input |
| Raw loop over fluentfp | Per Go Guide §4/§13: accumulating to slice, simple filter - raw loop clearer |

### 3.4 API Changes

**GetReleaseTracks** now populates `Release.Discs`:
```go
for discIdx, medium := range r.Media {
    disc := Disc{Num: discIdx + 1}
    for _, track := range medium.Tracks {
        t := Track{
            Num:     track.Position,
            Title:   track.Title,
            Artist:  getTrackArtist(track, r.ArtistCredit),
            DiscNum: discIdx + 1,
        }
        disc.Tracks = append(disc.Tracks, t)
        release.Tracks = append(release.Tracks, t)  // Keep flat list for compat
    }
    release.Discs = append(release.Discs, disc)
}
```

### 3.5 CLI Integration

```go
// Flag definition
discFlag := flag.Int("disc", 0, "Disc number for multi-disc albums (overrides auto-detect)")

// Usage in main.go
if *discFlag > 0 {
    // User override - validate against disc count
    if *discFlag > fullRelease.DiscCount {
        fmt.Fprintf(os.Stderr, "Error: --disc %d but release only has %d disc(s)\n",
            *discFlag, fullRelease.DiscCount)
        os.Exit(1)
    }
    discNum = *discFlag
} else {
    // Auto-detect
    discNum = musicbrainz.MatchDiscByTrackCount(*fullRelease, len(wavFiles))
    if discNum == 0 && fullRelease.DiscCount > 1 {
        fmt.Printf("Warning: Could not determine which disc. Use --disc N to specify.\n")
    }
}
```

### 3.6 Files Created/Modified

| File | Status |
|------|--------|
| `internal/musicbrainz/lookup.go` | ✓ Added Disc struct, Discs field, DiscNum on Track |
| `internal/musicbrainz/disc_match.go` | ✓ Created (39 LOC) |
| `internal/musicbrainz/disc_match_test.go` | ✓ Created (7 tests, 2 benchmarks) |
| `cmd/cd-encode/main.go` | ✓ Added `--disc` flag, auto-detect logic |
| `internal/encode/tag_integration_test.go` | ✓ Added TPOS verification (table-driven) |

### 3.7 Testing Strategy

**Unit Tests** (`disc_match_test.go`):
- `TestMatchDiscByTrackCount_SingleDisc` - Single disc returns 1
- `TestMatchDiscByTrackCount_MultiDisc_UniqueMatch` - Unique match returns disc number
- `TestMatchDiscByTrackCount_MultiDisc_MatchFirstDisc` - First disc can match
- `TestMatchDiscByTrackCount_Ambiguous` - Same track count returns 0
- `TestMatchDiscByTrackCount_NoMatch` - No matching count returns 0
- `TestMatchDiscByTrackCount_ThreeDiscs` - Works with 3+ discs
- `TestMatchDiscByTrackCount_EmptyDiscs` - No disc info returns 0

**Integration Tests** (`tag_integration_test.go`):
- `TestTagSet_Apply_DiscNumber` - Table-driven: verifies TPOS tag written correctly

**Benchmarks**:
- `BenchmarkMatchDiscByTrackCount_SingleDisc` - 0.42 ns/op, 0 allocs
- `BenchmarkMatchDiscByTrackCount_MultiDisc` - 18.98 ns/op, 1 alloc

---

## Maintenance Notes

**UC4 Implementation** (completed):
- `internal/metadata/metadata.go` - 120 LOC
- `internal/metadata/metadata_test.go` - 17 tests
- `cmd/cd-encode/main.go` - Added `--metadata` and `--strict` flags
- Uses FluentFP `slice.MapTo[R]().To()` for track mapping
- Error handling: warnings by default, `--strict` for fatal errors

**UC6 Implementation** (completed):
- `internal/musicbrainz/disc_match.go` - 39 LOC
- `internal/musicbrainz/disc_match_test.go` - 7 tests, 2 benchmarks
- `cmd/cd-encode/main.go` - Added `--disc` flag, auto-detect logic
- Value semantics after benchmarking (documented in code comment)
- Table-driven TPOS integration test
