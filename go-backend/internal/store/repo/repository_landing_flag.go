package repo

import (
	"errors"
	"strings"
	"unicode/utf8"

	"go-backend/internal/store/model"
)

// Plan 406 「国旗」: a landing node may put its region's flag emoji before
// its name in everything a client sees (share links, client configs,
// subscription node names). The stored name never changes; the flag is
// added at output time, so an off node (every node made before plan 406)
// renders byte-identical.

// LandingNameFlagAuto is the stored value of 「自动」 (the server's region).
const LandingNameFlagAuto = "auto"

// LandingNameFlagOff is the API value of a node without a flag (stored "").
const LandingNameFlagOff = "off"

// landingFlagRegionCodes mirrors REGION_CODES of
// vite-frontend/src/utils/region.ts (the picker's full list; a test keeps
// both in sync).
var landingFlagRegionCodes = func() map[string]bool {
	out := map[string]bool{}
	for _, c := range strings.Fields("AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW") {
		out[c] = true
	}
	return out
}()

// ErrLandingNameFlag: a nameFlag that is neither off, auto nor a known code.
var ErrLandingNameFlag = errors.New("国旗须为关闭、自动或两位地区代码")

// NormalizeLandingNameFlag turns an API value into the stored one: ""/off →
// "", auto → "auto", a known region code (any case) → upper case.
func NormalizeLandingNameFlag(v string) (string, error) {
	v = strings.TrimSpace(v)
	switch strings.ToLower(v) {
	case "", LandingNameFlagOff:
		return "", nil
	case LandingNameFlagAuto:
		return LandingNameFlagAuto, nil
	}
	code := strings.ToUpper(v)
	if !landingFlagRegionCodes[code] {
		return "", ErrLandingNameFlag
	}
	return code, nil
}

// LandingNameFlagMode is the API value of a stored flag: off / auto / code.
func LandingNameFlagMode(stored string) string {
	switch stored {
	case "":
		return LandingNameFlagOff
	case LandingNameFlagAuto:
		return LandingNameFlagAuto
	}
	return stored
}

// LandingFlagAutoRegion is what 「自动」 means on a server: a native server's
// 「显示地区」 if an admin set one, else its node's region; "" for a shared
// server (妙妙屋) or a node without a region. No IP lookup.
func LandingFlagAutoRegion(s *model.LandingServer, nodeRegion string) string {
	if s == nil || s.Source != "native" || s.NodeID <= 0 {
		return ""
	}
	code := strings.ToUpper(strings.TrimSpace(s.RegionOverride))
	if code == "" {
		code = strings.ToUpper(strings.TrimSpace(nodeRegion))
	}
	if !landingFlagRegionCodes[code] {
		return ""
	}
	return code
}

// landingNameFlagRegion is the region a node's flag shows ("" = none) given
// its server's auto region.
func landingNameFlagRegion(stored, auto string) string {
	switch stored {
	case "":
		return ""
	case LandingNameFlagAuto:
		return auto
	}
	if landingFlagRegionCodes[stored] {
		return stored
	}
	return ""
}

// RegionFlagEmoji is the flag emoji of a region code (two regional
// indicator symbols), "" for anything else.
func RegionFlagEmoji(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z' {
		return ""
	}
	return string([]rune{rune(code[0]-'A') + 0x1F1E6, rune(code[1]-'A') + 0x1F1E6})
}

// startsWithFlag: the name already begins with a flag (two regional
// indicator symbols), e.g. typed 「🇨🇳 HiNet」.
func startsWithFlag(name string) bool {
	isRI := func(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }
	r1, n := utf8.DecodeRuneInString(name)
	if !isRI(r1) {
		return false
	}
	r2, _ := utf8.DecodeRuneInString(name[n:])
	return isRI(r2)
}

// LandingFlagName is name with the flag of code in front ("🇹🇼 name");
// unchanged without a code, for an empty name, or when the name already
// starts with a flag (never two).
func LandingFlagName(name, code string) string {
	flag := RegionFlagEmoji(code)
	if flag == "" || name == "" || startsWithFlag(name) {
		return name
	}
	return flag + " " + name
}

// LandingNodeFlagShown is the region whose flag the node's name actually
// carries: "" when off, without a region, or when its name already starts
// with a flag.
func LandingNodeFlagShown(n model.LandingNode, auto string) string {
	code := landingNameFlagRegion(n.NameFlag, auto)
	if code == "" || n.Name == "" || startsWithFlag(n.Name) {
		return ""
	}
	return code
}

// LandingServerFlagAutos is LandingFlagAutoRegion for many servers with at
// most one node query (none when no server is native).
func (r *Repository) LandingServerFlagAutos(servers []*model.LandingServer) (map[int64]string, error) {
	out := map[int64]string{}
	ids := []int64{}
	for _, s := range servers {
		if s != nil && s.Source == "native" && s.NodeID > 0 {
			ids = append(ids, s.NodeID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	regions, err := r.NodeRegions(ids)
	if err != nil {
		return out, err
	}
	for _, s := range servers {
		if s != nil {
			if code := LandingFlagAutoRegion(s, regions[s.NodeID]); code != "" {
				out[s.ID] = code
			}
		}
	}
	return out, nil
}

// LandingNameFlagRegions maps node id → the region of its flag (absent = no
// flag): the node's own names and the rules landing on it get it, each name
// unless it already starts with a flag (LandingFlagName). One node query, and
// only when a node uses 「自动」 on a native server; off nodes cost nothing.
func (r *Repository) LandingNameFlagRegions(nodes []model.LandingNode, servers map[int64]*model.LandingServer) (map[int64]string, error) {
	out := map[int64]string{}
	var autoServers []*model.LandingServer
	seen := map[int64]bool{}
	for _, n := range nodes {
		if n.NameFlag != LandingNameFlagAuto {
			continue
		}
		if s := servers[n.LandingServerID]; s != nil && !seen[s.ID] {
			seen[s.ID] = true
			autoServers = append(autoServers, s)
		}
	}
	autos, err := r.LandingServerFlagAutos(autoServers)
	if err != nil {
		return out, err
	}
	for _, n := range nodes {
		if code := landingNameFlagRegion(n.NameFlag, autos[n.LandingServerID]); code != "" {
			out[n.ID] = code
		}
	}
	return out, nil
}

// withLandingNameFlag is n named with its flag (for its links and client
// configs); n itself when it shows none.
func (r *Repository) withLandingNameFlag(n model.LandingNode, s *model.LandingServer) (model.LandingNode, error) {
	if n.NameFlag == "" || s == nil {
		return n, nil
	}
	codes, err := r.LandingNameFlagRegions([]model.LandingNode{n}, map[int64]*model.LandingServer{s.ID: s})
	if err != nil {
		return n, err
	}
	n.Name = LandingFlagName(n.Name, codes[n.ID])
	return n, nil
}

// SetLandingNodeNameFlag stores a node's flag (already normalized). A column
// write only: the flag never reaches an agent or 妙妙屋, so no revision bump.
func (r *Repository) SetLandingNodeNameFlag(id int64, stored string) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.LandingNode{}).Where("id = ?", id).Update("name_flag", stored).Error
}
