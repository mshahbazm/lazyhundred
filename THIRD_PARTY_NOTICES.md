# Third-party notices

The project license covers LazyHundred’s original code. The following assets have separate terms. Dependencies retain their own licenses.

## DM Sans

The regular and bold font data in [dmSans.ts](packages/cv/src/fonts/dmSans.ts) are subsets of DM Sans for Latin text and punctuation. The embedded fonts carry this notice.

> Copyright 2014-2017 Indian Type Foundry (info@indiantypefoundry.com) with Reserved Font Name 'Poppins'. Copyright 2019 Google LLC.

The font software remains under the [SIL Open Font License 1.1](LICENSES/DM-Sans-OFL-1.1.txt). The notice and license accompany the [upstream font release](https://github.com/google/fonts/tree/03cd45cdb82c91854839a76eca909812e49e6fed/ofl/dmsans). Include them when redistributing the font software.

## Geographic data

The [places index](apps/backend/crawl/rules/data/places.json) is derived from the [GeoNames](https://www.geonames.org/) cities1000 and admin1CodesASCII [downloads](https://download.geonames.org/export/dump/), licensed under [Creative Commons Attribution 4.0 International](https://creativecommons.org/licenses/by/4.0/). The [index builder](apps/backend/crawl/rules/places_build.go) filters and normalizes place names, ranks matches by population and combines the results into a lookup table.

## Brand assets

The Europass-style CV templates are independent implementations. LazyHundred is unaffiliated with Europass. The integration interface also includes names and logos of third-party services. Those marks belong to their respective owners. The code license grants no rights to those marks. Their use does not imply endorsement.
