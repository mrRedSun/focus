// Package countries is the reference data of the geography games: the 193 UN
// members and the two observer states, with their capitals and flags.
package countries

import "slices"

// Region is a part of the world, by the UN geoscheme (Cyprus, an EU member,
// is listed under Europe).
type Region string

const (
	Africa   Region = "Africa"
	Americas Region = "Americas"
	Asia     Region = "Asia"
	Europe   Region = "Europe"
	Oceania  Region = "Oceania"
)

// Tier is how familiar a country is to most people.
type Tier int

const (
	WidelyKnown Tier = 1
	Known       Tier = 2
	LittleKnown Tier = 3
)

// Country is one country.
type Country struct {
	// Code is the ISO 3166-1 alpha-2 code in upper case.
	Code string
	// Name is the English short name.
	Name string
	// Capital is the constitutional or official capital, "" for a country
	// without an agreed official one.
	Capital string
	Region  Region
	Tier    Tier
}

// All returns every country, by name.
func All() []Country { return slices.Clone(all) }
