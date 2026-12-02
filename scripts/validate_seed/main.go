package main

// Validates data/relations.seed.json before it ships: every reference must exist
// in the Quran dataset, each pair must be canonical and unique, and the file must
// parse as the expected list. The application imports this seed additively, so a
// malformed or reversed entry would silently become an untraceable production row.

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type seedPair struct {
	Ayah1    string `json:"ayah1"`
	Ayah2    string `json:"ayah2"`
	Category string `json:"category"`
	Note     string `json:"note"`
}

type ayah struct {
	Surah int `json:"surah"`
	Ayah  int `json:"ayah"`
}

type position struct {
	surah int
	ayah  int
}

func (p position) before(other position) bool {
	if p.surah != other.surah {
		return p.surah < other.surah
	}
	return p.ayah < other.ayah
}

func parseReference(ref string) (position, error) {
	parts := strings.Split(ref, ":")
	if len(parts) != 2 {
		return position{}, fmt.Errorf("invalid reference %q", ref)
	}
	surah, err := strconv.Atoi(parts[0])
	if err != nil {
		return position{}, fmt.Errorf("invalid surah in %q", ref)
	}
	number, err := strconv.Atoi(parts[1])
	if err != nil {
		return position{}, fmt.Errorf("invalid ayah in %q", ref)
	}
	return position{surah: surah, ayah: number}, nil
}

func run(seedPath, quranPath string) error {
	seedRaw, err := os.ReadFile(seedPath)
	if err != nil {
		return fmt.Errorf("read seed: %w", err)
	}
	var pairs []seedPair
	if err := json.Unmarshal(seedRaw, &pairs); err != nil {
		return fmt.Errorf("parse seed: %w", err)
	}
	if len(pairs) == 0 {
		return fmt.Errorf("seed contains no pairs")
	}

	quranRaw, err := os.ReadFile(quranPath)
	if err != nil {
		return fmt.Errorf("read quran: %w", err)
	}
	var ayahs []ayah
	if err := json.Unmarshal(quranRaw, &ayahs); err != nil {
		return fmt.Errorf("parse quran: %w", err)
	}
	known := make(map[position]struct{}, len(ayahs))
	for _, item := range ayahs {
		known[position{surah: item.Surah, ayah: item.Ayah}] = struct{}{}
	}

	seen := make(map[string]string, len(pairs))
	categories := make(map[string]int)
	for index, pair := range pairs {
		first, err := parseReference(pair.Ayah1)
		if err != nil {
			return fmt.Errorf("pair %d: %w", index, err)
		}
		second, err := parseReference(pair.Ayah2)
		if err != nil {
			return fmt.Errorf("pair %d: %w", index, err)
		}
		if _, ok := known[first]; !ok {
			return fmt.Errorf("pair %d: %s is not in the Quran dataset", index, pair.Ayah1)
		}
		if _, ok := known[second]; !ok {
			return fmt.Errorf("pair %d: %s is not in the Quran dataset", index, pair.Ayah2)
		}
		if !first.before(second) {
			return fmt.Errorf("pair %d (%s - %s) is not in canonical order", index, pair.Ayah1, pair.Ayah2)
		}
		key := pair.Ayah1 + "|" + pair.Ayah2
		if previous, ok := seen[key]; ok {
			return fmt.Errorf("pair %d (%s - %s) duplicates %s", index, pair.Ayah1, pair.Ayah2, previous)
		}
		seen[key] = pair.Ayah1 + " - " + pair.Ayah2
		label := pair.Category
		if label == "" {
			label = "(none)"
		}
		categories[label]++
	}

	names := make([]string, 0, len(categories))
	for name := range categories {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, fmt.Sprintf("%s=%d", name, categories[name]))
	}
	fmt.Printf("OK: %d curated pairs validated in %s\n", len(pairs), seedPath)
	fmt.Printf("Categories: %s\n", strings.Join(parts, ", "))
	return nil
}

func main() {
	seedPath := "data/relations.seed.json"
	quranPath := "data/quran.json"
	if len(os.Args) > 1 {
		seedPath = os.Args[1]
	}
	if len(os.Args) > 2 {
		quranPath = os.Args[2]
	}
	if err := run(seedPath, quranPath); err != nil {
		fmt.Fprintf(os.Stderr, "validation failed: %v\n", err)
		os.Exit(1)
	}
}
