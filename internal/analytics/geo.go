package analytics

import (
	"slices"
	"strings"
)

// continents lists the ISO 3166-1 country codes on each continent, by
// the two-letter continent codes the dashboard names (AF Africa, AN
// Antarctica, AS Asia, EU Europe, NA North America, OC Oceania, SA South
// America). Countries on two continents are where most people place
// them: Russia and Turkey in Europe, Egypt in Africa.
var continents = map[string]string{
	"AF": "AO BF BI BJ BW CD CF CG CI CM CV DJ DZ EG EH ER ET GA GH GM GN GQ GW KE KM LR LS LY MA MG ML MR MU MW MZ NA NE NG RE RW SC SD SH SL SN SO SS ST SZ TD TG TN TZ UG YT ZA ZM ZW",
	"AN": "AQ BV GS HM TF",
	"AS": "AE AF AM AZ BD BH BN BT CC CN CX GE HK ID IL IN IO IQ IR JO JP KG KH KP KR KW KZ LA LB LK MM MN MO MV MY NP OM PH PK PS QA SA SG SY TH TJ TL TM TW UZ VN YE",
	"EU": "AD AL AT AX BA BE BG BY CH CY CZ DE DK EE ES FI FO FR GB GG GI GR HR HU IE IM IS IT JE LI LT LU LV MC MD ME MK MT NL NO PL PT RO RS RU SE SI SJ SK SM TR UA VA XK",
	"NA": "AG AI AW BB BL BM BQ BS BZ CA CR CU CW DM DO GD GL GP GT HN HT JM KN KY LC MF MQ MS MX NI PA PM PR SV SX TC TT US VC VG VI",
	"OC": "AS AU CK FJ FM GU KI MH MP NC NF NR NU NZ PF PG PN PW SB TK TO TV UM VU WF WS",
	"SA": "AR BO BR CL CO EC FK GF GY PE PY SR UY VE",
}

// continentExpr is the SQL that turns the country column into its
// continent: transform() with the two lists as literals. Built once from
// the fixed table above, never from a request.
var continentExpr = func() string {
	var codes, conts []string
	for _, cont := range slices.Sorted(func(yield func(string) bool) {
		for k := range continents {
			if !yield(k) {
				return
			}
		}
	}) {
		for cc := range strings.FieldsSeq(continents[cont]) {
			codes = append(codes, "'"+cc+"'")
			conts = append(conts, "'"+cont+"'")
		}
	}
	return "transform(country, [" + strings.Join(codes, ",") + "], [" + strings.Join(conts, ",") + "], '')"
}()

// placeExpr names a city or region with its country, "IN|Mumbai", since
// names alone repeat across countries and the dashboard shows a flag.
func placeExpr(column string) string {
	return "if(" + column + " = '' OR country = '', '', concat(country, '|', " + column + "))"
}
