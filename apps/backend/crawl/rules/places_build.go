package rules

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// BuildPlaces makes data/places.json from GeoNames (CC BY 4.0,
// https://www.geonames.org): cities1000.txt (every town of 1,000+ people,
// ~170k, so small German or French towns resolve too) and admin1CodesASCII.txt,
// both in dir. Each name maps to the countries that have a town by that name,
// biggest first, so a sure name (Bielefeld) is told from a doubtful one
// (Cambridge: GB or US). Rerun only to refresh the list (`crawl:places`).
func BuildPlaces(dir string) (out []byte, cityNames, regionNames int, err error) {
	// Local and older names are kept only for big cities ("München", "Wien", "Bombay"),
	// and count as a smaller town ("Lüchow" is also an old name of Luzhou, CN).
	const altNamesFromPopulation, altNameDiscount = 100_000, 10
	// At most this many countries per name: enough to settle doubt, small enough to load fast.
	const countriesPerName = 3

	latinOnly := regexp.MustCompile(`^[\p{Latin}\s'.-]+$`)
	code := regexp.MustCompile(`^[A-Z]{2,4}$`)
	bracket := regexp.MustCompile(`\s*\(.*\)\s*$`)

	// name → country → biggest population with that name there
	cities := map[string]map[string]float64{}
	addCity := func(name, country string, population float64) {
		key := PlaceKey(name)
		if len([]rune(key)) < 3 {
			return
		}
		if cities[key] == nil {
			cities[key] = map[string]float64{}
		}
		cities[key][country] = max(cities[key][country], population)
	}

	// Columns: geonameid, name, asciiname, alternatenames, lat, lng, class, code, country, cc2, admin1…, population (14)
	err = eachLine(filepath.Join(dir, "cities1000.txt"), func(line string) {
		cols := strings.Split(line, "\t")
		if len(cols) < 15 {
			return
		}
		name, ascii, alternates, country := cols[1], cols[2], cols[3], cols[8]
		population, _ := strconv.ParseFloat(cols[14], 64)
		if population < 1000 { // rows without a head count
			return
		}
		// "Kempten (Allgäu)" is also written "Kempten".
		for _, n := range []string{name, ascii, bracket.ReplaceAllString(name, "")} {
			addCity(n, country, population)
		}
		if population >= altNamesFromPopulation {
			for _, alt := range strings.Split(alternates, ",") {
				// Latin-script names only, and no codes ("ALV").
				if latinOnly.MatchString(alt) && !code.MatchString(alt) {
					addCity(alt, country, population/altNameDiscount)
				}
			}
		}
	})
	if err != nil {
		return nil, 0, 0, err
	}

	// States and provinces ("Bavaria", "Ontario", "Île-de-France"): kept only when one country has that name.
	owners := map[string]map[string]bool{}
	err = eachLine(filepath.Join(dir, "admin1CodesASCII.txt"), func(line string) {
		cols := strings.Split(line, "\t")
		if len(cols) < 2 || cols[0] == "" || cols[1] == "" {
			return
		}
		country, _, _ := strings.Cut(cols[0], ".")
		names := []string{cols[1]}
		if len(cols) > 2 {
			names = append(names, cols[2])
		}
		for _, n := range names {
			key := PlaceKey(n)
			if len([]rune(key)) < 3 {
				continue
			}
			if owners[key] == nil {
				owners[key] = map[string]bool{}
			}
			owners[key][country] = true
		}
	})
	if err != nil {
		return nil, 0, 0, err
	}

	file := struct {
		Source  string              `json:"source"`
		Cities  map[string][][2]any `json:"cities"`
		Regions map[string]string   `json:"regions"`
	}{
		Source:  "GeoNames cities1000 + admin1CodesASCII (CC BY 4.0)",
		Cities:  make(map[string][][2]any, len(cities)),
		Regions: map[string]string{},
	}
	for key, byCountry := range cities {
		list := make([]townIn, 0, len(byCountry))
		for c, p := range byCountry {
			list = append(list, townIn{Country: c, People: p})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].People != list[j].People {
				return list[i].People > list[j].People
			}
			return list[i].Country < list[j].Country
		})
		pairs := [][2]any{}
		for _, t := range list[:min(len(list), countriesPerName)] {
			pairs = append(pairs, [2]any{t.Country, t.People})
		}
		file.Cities[key] = pairs
	}
	for key, cs := range owners {
		if len(cs) == 1 {
			for c := range cs {
				file.Regions[key] = c
			}
		}
	}
	out, err = json.Marshal(file)
	return out, len(file.Cities), len(file.Regions), err
}

func eachLine(path string, fn func(string)) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("places: %w", err)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 1<<20), 16<<20) // alternatenames lines run long
	for s.Scan() {
		fn(s.Text())
	}
	return s.Err()
}
