package service

import (
	"fmt"
	"strings"

	"base-admin/modules/erp/qms/internal/types"
	"base-admin/modules/erp/qms/model"
)

// ==================== GB/T 2828.1-2012 (ISO 2859-1) 抽样表引擎 ====================

type aqlLotRange struct {
	Min    int               `json:"min"`
	Max    int               `json:"max"` // 0 means infinity
	Label  string            `json:"label"`
	Levels map[string]string `json:"levels"`
}

// 表1：样本量字码表
var gbt2828LotRanges = []aqlLotRange{
	{2, 8, "2 ~ 8", map[string]string{"S1": "A", "S2": "A", "S3": "A", "S4": "A", "GI": "A", "GII": "A", "GIII": "B"}},
	{9, 15, "9 ~ 15", map[string]string{"S1": "A", "S2": "A", "S3": "A", "S4": "A", "GI": "A", "GII": "B", "GIII": "C"}},
	{16, 25, "16 ~ 25", map[string]string{"S1": "A", "S2": "A", "S3": "B", "S4": "B", "GI": "B", "GII": "C", "GIII": "D"}},
	{26, 50, "26 ~ 50", map[string]string{"S1": "A", "S2": "B", "S3": "B", "S4": "C", "GI": "C", "GII": "D", "GIII": "E"}},
	{51, 90, "51 ~ 90", map[string]string{"S1": "B", "S2": "B", "S3": "C", "S4": "C", "GI": "C", "GII": "E", "GIII": "F"}},
	{91, 150, "91 ~ 150", map[string]string{"S1": "B", "S2": "B", "S3": "C", "S4": "D", "GI": "D", "GII": "F", "GIII": "G"}},
	{151, 280, "151 ~ 280", map[string]string{"S1": "B", "S2": "C", "S3": "D", "S4": "E", "GI": "E", "GII": "G", "GIII": "H"}},
	{281, 500, "281 ~ 500", map[string]string{"S1": "B", "S2": "C", "S3": "D", "S4": "E", "GI": "F", "GII": "H", "GIII": "J"}},
	{501, 1200, "501 ~ 1200", map[string]string{"S1": "C", "S2": "C", "S3": "E", "S4": "F", "GI": "G", "GII": "J", "GIII": "K"}},
	{1201, 3200, "1201 ~ 3200", map[string]string{"S1": "C", "S2": "D", "S3": "E", "S4": "G", "GI": "H", "GII": "K", "GIII": "L"}},
	{3201, 10000, "3201 ~ 10000", map[string]string{"S1": "C", "S2": "D", "S3": "F", "S4": "G", "GI": "J", "GII": "L", "GIII": "M"}},
	{10001, 35000, "10001 ~ 35000", map[string]string{"S1": "C", "S2": "D", "S3": "F", "S4": "H", "GI": "K", "GII": "M", "GIII": "N"}},
	{35001, 150000, "35001 ~ 150000", map[string]string{"S1": "D", "S2": "E", "S3": "G", "S4": "J", "GI": "L", "GII": "N", "GIII": "P"}},
	{150001, 500000, "150001 ~ 500000", map[string]string{"S1": "D", "S2": "E", "S3": "G", "S4": "J", "GI": "M", "GII": "P", "GIII": "Q"}},
	{500001, 0, "500001 以上", map[string]string{"S1": "D", "S2": "E", "S3": "H", "S4": "K", "GI": "N", "GII": "Q", "GIII": "R"}},
}

var aqlCodeLetters = []string{"A", "B", "C", "D", "E", "F", "G", "H", "J", "K", "L", "M", "N", "P", "Q", "R"}

var aqlStandardValues = []string{"0.065", "0.10", "0.15", "0.25", "0.40", "0.65", "1.0", "1.5", "2.5", "4.0", "6.5"}

var aqlSampleSizesNormal = map[string]int{
	"A": 2, "B": 3, "C": 5, "D": 8, "E": 13, "F": 20, "G": 32, "H": 50,
	"J": 80, "K": 125, "L": 200, "M": 315, "N": 500, "P": 800, "Q": 1250, "R": 2000,
}

var aqlSampleSizesReduced = map[string]int{
	"A": 2, "B": 2, "C": 2, "D": 3, "E": 5, "F": 8, "G": 13, "H": 20,
	"J": 32, "K": 50, "L": 80, "M": 125, "N": 200, "P": 315, "Q": 500, "R": 800,
}

// aqlCell: Ac >= 0 means direct plan; Ac == -1 means arrow DOWN (↓); Ac == -2 means arrow UP (↑)
type aqlCell struct {
	Ac int
	Re int
}

const (
	aqlDown = -1
	aqlUp   = -2
)

func d() aqlCell           { return aqlCell{Ac: aqlDown} }
func u() aqlCell           { return aqlCell{Ac: aqlUp} }
func p(ac, re int) aqlCell { return aqlCell{Ac: ac, Re: re} }

// 表2-A：正常检验一次抽样方案
var aqlNormalTable = map[string][]aqlCell{
	"A": {d(), d(), d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1)},
	"B": {d(), d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1), u()},
	"C": {d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1), u(), d()},
	"D": {d(), d(), d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(1, 2)},
	"E": {d(), d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3)},
	"F": {d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4)},
	"G": {d(), d(), d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6)},
	"H": {d(), d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(7, 8)},
	"J": {d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(7, 8), p(10, 11)},
	"K": {d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(7, 8), p(10, 11), p(14, 15)},
	"L": {p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(7, 8), p(10, 11), p(14, 15), p(21, 22)},
	"M": {u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(7, 8), p(10, 11), p(14, 15), p(21, 22), u()},
	"N": {d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(7, 8), p(10, 11), p(14, 15), p(21, 22), u(), u()},
	"P": {p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(7, 8), p(10, 11), p(14, 15), p(21, 22), u(), u(), u()},
	"Q": {p(2, 3), p(3, 4), p(5, 6), p(7, 8), p(10, 11), p(14, 15), p(21, 22), u(), u(), u(), u()},
	"R": {p(3, 4), p(5, 6), p(7, 8), p(10, 11), p(14, 15), p(21, 22), u(), u(), u(), u(), u()},
}

// 表2-B：加严检验一次抽样方案
var aqlTightenedTable = map[string][]aqlCell{
	"A": {d(), d(), d(), d(), d(), d(), d(), d(), d(), d(), d()},
	"B": {d(), d(), d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1)},
	"C": {d(), d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1), u()},
	"D": {d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1), u(), d()},
	"E": {d(), d(), d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(1, 2)},
	"F": {d(), d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3)},
	"G": {d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4)},
	"H": {d(), d(), d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6)},
	"J": {d(), d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(8, 9)},
	"K": {d(), d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(8, 9), p(12, 13)},
	"L": {d(), p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(8, 9), p(12, 13), p(18, 19)},
	"M": {p(0, 1), u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(8, 9), p(12, 13), p(18, 19), u()},
	"N": {u(), d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(8, 9), p(12, 13), p(18, 19), u(), u()},
	"P": {d(), p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(8, 9), p(12, 13), p(18, 19), u(), u(), u()},
	"Q": {p(1, 2), p(2, 3), p(3, 4), p(5, 6), p(8, 9), p(12, 13), p(18, 19), u(), u(), u(), u()},
	"R": {p(2, 3), p(3, 4), p(5, 6), p(8, 9), p(12, 13), p(18, 19), u(), u(), u(), u(), u()},
}

// 表2-C：放宽检验一次抽样方案
var aqlReducedTable = map[string][]aqlCell{
	"A": {d(), d(), d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1)},
	"B": {d(), d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1), u()},
	"C": {d(), d(), d(), d(), d(), d(), d(), d(), p(0, 1), u(), d()},
	"D": {d(), d(), d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(0, 2)},
	"E": {d(), d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(0, 2), p(1, 3)},
	"F": {d(), d(), d(), d(), d(), p(0, 1), u(), d(), p(0, 2), p(1, 3), p(1, 4)},
	"G": {d(), d(), d(), d(), p(0, 1), u(), d(), p(0, 2), p(1, 3), p(1, 4), p(2, 5)},
	"H": {d(), d(), d(), p(0, 1), u(), d(), p(0, 2), p(1, 3), p(1, 4), p(2, 5), p(3, 6)},
	"J": {d(), d(), p(0, 1), u(), d(), p(0, 2), p(1, 3), p(1, 4), p(2, 5), p(3, 6), p(5, 8)},
	"K": {d(), p(0, 1), u(), d(), p(0, 2), p(1, 3), p(1, 4), p(2, 5), p(3, 6), p(5, 8), p(7, 10)},
	"L": {p(0, 1), u(), d(), p(0, 2), p(1, 3), p(1, 4), p(2, 5), p(3, 6), p(5, 8), p(7, 10), p(10, 13)},
	"M": {u(), d(), p(0, 2), p(1, 3), p(1, 4), p(2, 5), p(3, 6), p(5, 8), p(7, 10), p(10, 13), u()},
	"N": {d(), p(0, 2), p(1, 3), p(1, 4), p(2, 5), p(3, 6), p(5, 8), p(7, 10), p(10, 13), u(), u()},
	"P": {p(0, 2), p(1, 3), p(1, 4), p(2, 5), p(3, 6), p(5, 8), p(7, 10), p(10, 13), u(), u(), u()},
	"Q": {p(1, 3), p(1, 4), p(2, 5), p(3, 6), p(5, 8), p(7, 10), p(10, 13), u(), u(), u(), u()},
	"R": {p(1, 4), p(2, 5), p(3, 6), p(5, 8), p(7, 10), p(10, 13), u(), u(), u(), u(), u()},
}

func normalizeAQL(aql string) string {
	s := strings.TrimSpace(aql)
	switch s {
	case "0.1":
		return "0.10"
	case "0.4":
		return "0.40"
	case "1", "1.00":
		return "1.0"
	case "4", "4.00":
		return "4.0"
	}
	return s
}

func findAQLColIndex(aql string) int {
	norm := normalizeAQL(aql)
	for idx, v := range aqlStandardValues {
		if v == norm {
			return idx
		}
	}
	return -1
}

func findCodeLetterIndex(letter string) int {
	for idx, l := range aqlCodeLetters {
		if l == letter {
			return idx
		}
	}
	return -1
}

func lookupCodeLetter(lotQty int, level string) string {
	lvl := strings.ToUpper(strings.TrimSpace(level))
	if lvl == "" {
		lvl = "GII"
	}
	if lotQty <= 1 {
		return "A"
	}
	for _, r := range gbt2828LotRanges {
		if lotQty >= r.Min && (r.Max == 0 || lotQty <= r.Max) {
			if code, ok := r.Levels[lvl]; ok {
				return code
			}
			return r.Levels["GII"]
		}
	}
	return "R"
}

// CalculateAQLPlan 计算 GB/T 2828.1 一次抽样方案。
func CalculateAQLPlan(req types.AQLCalcReq) (*types.AQLPlanResult, error) {
	if req.LotQty <= 0 {
		return nil, fmt.Errorf("批量数量必须大于 0")
	}
	level := strings.ToUpper(strings.TrimSpace(req.InspectionLevel))
	if level == "" {
		level = "GII"
	}
	aql := normalizeAQL(req.AqlValue)
	if aql == "" {
		aql = "1.0"
	}
	colIdx := findAQLColIndex(aql)
	if colIdx < 0 {
		return nil, fmt.Errorf("不支持的 AQL 值: %s（支持 0.065 ~ 6.5 标准值）", req.AqlValue)
	}
	strictness := strings.ToUpper(strings.TrimSpace(req.Strictness))
	if strictness == "" {
		strictness = "NORMAL"
	}

	if strictness == "EXEMPT" {
		return &types.AQLPlanResult{
			LotQty:          req.LotQty,
			InspectionLevel: level,
			AqlValue:        aql,
			Strictness:      "EXEMPT",
			OriginalLetter:  "EXEMPT",
			EffectiveLetter: "EXEMPT",
			SampleSize:      0,
			AcQty:           0,
			ReQty:           1,
			ArrowApplied:    "EXEMPT",
			Explanation:     "当前物料处于【免检】转移阶段，抽检数量为 0，可直接核对材质证明后免检放行。",
		}, nil
	}

	origLetter := lookupCodeLetter(req.LotQty, level)
	var table map[string][]aqlCell
	var sizeMap map[string]int
	switch strictness {
	case "TIGHTENED":
		table = aqlTightenedTable
		sizeMap = aqlSampleSizesNormal
	case "REDUCED":
		table = aqlReducedTable
		sizeMap = aqlSampleSizesReduced
	default:
		strictness = "NORMAL"
		table = aqlNormalTable
		sizeMap = aqlSampleSizesNormal
	}

	idx := findCodeLetterIndex(origLetter)
	if idx < 0 {
		idx = 0
	}

	arrow := "NONE"
	cell := table[aqlCodeLetters[idx]][colIdx]
	for cell.Ac == aqlDown || cell.Ac == aqlUp {
		if cell.Ac == aqlDown {
			arrow = "DOWN"
			if idx+1 < len(aqlCodeLetters) {
				idx++
			} else {
				break
			}
		} else if cell.Ac == aqlUp {
			arrow = "UP"
			if idx-1 >= 0 {
				idx--
			} else {
				break
			}
		}
		cell = table[aqlCodeLetters[idx]][colIdx]
	}

	if cell.Ac < 0 {
		cell = aqlCell{Ac: 0, Re: 1}
	}

	effLetter := aqlCodeLetters[idx]
	sampleSize := sizeMap[effLetter]
	explanation := fmt.Sprintf("依据 GB/T 2828.1（水平 %s，AQL=%s，%s）：批量 %d 对应原始字码 %s",
		level, aql, strictnessLabel(strictness), req.LotQty, origLetter)
	if effLetter != origLetter {
		explanation += fmt.Sprintf("，按标准箭头规则移至字码 %s", effLetter)
	}
	if sampleSize >= req.LotQty {
		sampleSize = req.LotQty
		arrow = "FULL_INSPECT"
		explanation += fmt.Sprintf("；因标准样本量 ≥ 批量，按 GB/T 2828.1 执行 100%% 全检（n=%d），接收数 Ac=%d，拒收数 Re=%d。", sampleSize, cell.Ac, cell.Re)
	} else {
		explanation += fmt.Sprintf("；抽检样本量 n=%d，接收数 Ac=%d，拒收数 Re=%d。", sampleSize, cell.Ac, cell.Re)
	}

	return &types.AQLPlanResult{
		LotQty:          req.LotQty,
		InspectionLevel: level,
		AqlValue:        aql,
		Strictness:      strictness,
		OriginalLetter:  origLetter,
		EffectiveLetter: effLetter,
		SampleSize:      sampleSize,
		AcQty:           cell.Ac,
		ReQty:           cell.Re,
		ArrowApplied:    arrow,
		Explanation:     explanation,
	}, nil
}

func strictnessLabel(s string) string {
	switch s {
	case "TIGHTENED":
		return "加严检验"
	case "REDUCED":
		return "放宽检验"
	case "EXEMPT":
		return "免检"
	default:
		return "正常检验"
	}
}

// GetAQLReferenceTables 返回 GB/T 2828.1 标准抽样表供前端渲染。
func GetAQLReferenceTables() map[string]any {
	buildPlanRows := func(tbl map[string][]aqlCell, sizes map[string]int) []map[string]any {
		rows := make([]map[string]any, 0, len(aqlCodeLetters))
		for _, letter := range aqlCodeLetters {
			row := map[string]any{
				"letter":     letter,
				"sampleSize": sizes[letter],
			}
			cells := tbl[letter]
			for ci, aql := range aqlStandardValues {
				c := cells[ci]
				if c.Ac == aqlDown {
					row[aql] = "↓"
				} else if c.Ac == aqlUp {
					row[aql] = "↑"
				} else {
					row[aql] = fmt.Sprintf("%d / %d", c.Ac, c.Re)
				}
			}
			rows = append(rows, row)
		}
		return rows
	}

	return map[string]any{
		"aqlValues":        aqlStandardValues,
		"inspectionLevels": []string{"S1", "S2", "S3", "S4", "GI", "GII", "GIII"},
		"lotRanges":        gbt2828LotRanges,
		"normalTable":      buildPlanRows(aqlNormalTable, aqlSampleSizesNormal),
		"tightenedTable":   buildPlanRows(aqlTightenedTable, aqlSampleSizesNormal),
		"reducedTable":     buildPlanRows(aqlReducedTable, aqlSampleSizesReduced),
	}
}

// EvaluateSwitchingTransition 执行 GB/T 2828.1 转移规则与免检升级/撤销逻辑。
func EvaluateSwitchingTransition(rule *model.QmsIqcRule, outcome string) string {
	if rule == nil {
		return ""
	}
	isPass := outcome == "PASS" || outcome == "EXEMPT_PASS"
	prevStage := rule.CurrentStage
	if prevStage == "" {
		prevStage = "NORMAL"
	}

	recent := append([]string{}, rule.RecentResults...)
	if isPass {
		recent = append(recent, "PASS")
	} else {
		recent = append(recent, "FAIL")
	}
	if len(recent) > 5 {
		recent = recent[len(recent)-5:]
	}
	rule.RecentResults = recent

	if isPass {
		rule.ConsecutivePass++
		rule.ConsecutiveFail = 0
	} else {
		rule.ConsecutivePass = 0
		if prevStage == "TIGHTENED" {
			rule.ConsecutiveFail++
		} else {
			rule.ConsecutiveFail = 1
		}
	}

	failInLast5 := 0
	for _, r := range recent {
		if r == "FAIL" {
			failInLast5++
		}
	}

	exemptThreshold := rule.ExemptThreshold
	if exemptThreshold <= 0 {
		exemptThreshold = 10
	}
	rejectLimit := rule.TightenedRejectLimit
	if rejectLimit <= 0 {
		rejectLimit = 5
	}

	switch prevStage {
	case "NORMAL":
		if !isPass && failInLast5 >= 2 {
			rule.CurrentStage = "TIGHTENED"
			rule.ConsecutivePass = 0
			return fmt.Sprintf("触发【正常→加严】转移：最近 %d 批中累计 %d 批不合格（GB/T 2828.1 连续不超过5批有2批拒收），下批起执行加严检验。", len(recent), failInLast5)
		}
		if isPass && rule.ExemptEnabled == "Y" && rule.ConsecutivePass >= exemptThreshold {
			rule.CurrentStage = "EXEMPT"
			return fmt.Sprintf("触发【正常→免检】转移：已连续 %d 批合格（达到免检阈值 %d 批），下批起自动转入免检放行。", rule.ConsecutivePass, exemptThreshold)
		}
		if isPass && rule.ConsecutivePass >= 10 {
			rule.CurrentStage = "REDUCED"
			return fmt.Sprintf("触发【正常→放宽】转移：已连续 %d 批合格（GB/T 2828.1 连续10批接收），下批起执行放宽检验。", rule.ConsecutivePass)
		}
		return fmt.Sprintf("维持【正常检验】：当前连续合格 %d 批，近5批不合格 %d 批。", rule.ConsecutivePass, failInLast5)

	case "TIGHTENED":
		if isPass && rule.ConsecutivePass >= 5 {
			rule.CurrentStage = "NORMAL"
			rule.ConsecutiveFail = 0
			return "触发【加严→正常】转移：加严检验下已连续 5 批合格，下批起恢复正常检验。"
		}
		if !isPass && rule.ConsecutiveFail >= rejectLimit {
			return fmt.Sprintf("触发【加严停收预警】：加严状态下已连续 %d 批不合格（上限 %d 批），建议暂停该供应商该物料收货并启动 SCAR 整改！", rule.ConsecutiveFail, rejectLimit)
		}
		return fmt.Sprintf("维持【加严检验】：当前连续合格 %d/5 批，连续不合格 %d/%d 批。", rule.ConsecutivePass, rule.ConsecutiveFail, rejectLimit)

	case "REDUCED":
		if !isPass {
			rule.CurrentStage = "NORMAL"
			return "触发【放宽→正常】转移：放宽检验出现不合格批次，下批起立即恢复正常检验。"
		}
		if rule.ExemptEnabled == "Y" && rule.ConsecutivePass >= exemptThreshold {
			rule.CurrentStage = "EXEMPT"
			return fmt.Sprintf("触发【放宽→免检】转移：连续合格达 %d 批（免检阈值 %d 批），下批起自动转入免检。", rule.ConsecutivePass, exemptThreshold)
		}
		return fmt.Sprintf("维持【放宽检验】：当前连续合格 %d 批。", rule.ConsecutivePass)

	case "EXEMPT":
		if !isPass {
			rule.CurrentStage = "TIGHTENED"
			return "触发【免检撤销→加严】转移：免检物料发生抽查不合格/异常，立即撤销免检资格并升级为加严检验！"
		}
		return fmt.Sprintf("维持【免检放行】：当前连续合格 %d 批。", rule.ConsecutivePass)
	}
	return "维持当前检验阶段。"
}
