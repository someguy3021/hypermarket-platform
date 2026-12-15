package assistant

import (
	"encoding/json"
	"fmt"
)

// The PC-build validator is a deterministic rules engine over catalog
// attributes (roadmap stage E6): the model never reasons about
// compatibility itself — it collects SKUs with search_products and asks
// this tool to verify the set.
//
// Contract with the Python mirror (assistant-py/tests/test_validator.py):
// the rules below and the test vectors in testdata/build_cases.json are the
// single source of truth — both implementations run the same fixture in
// their tests, so the two validators cannot drift apart silently.

// BuildRole is one slot of a PC build (the tool argument keys).
type BuildRole string

const (
	RoleCPU         BuildRole = "cpu"
	RoleGPU         BuildRole = "gpu"
	RoleMotherboard BuildRole = "motherboard"
	RoleRAM         BuildRole = "ram"
	RolePSU         BuildRole = "psu"
	RoleSSD         BuildRole = "ssd"
	RoleCase        BuildRole = "case"
)

// roleTitles is the RU display name per role (reports quote them).
var roleTitles = map[BuildRole]string{
	RoleCPU:         "процессор",
	RoleGPU:         "видеокарта",
	RoleMotherboard: "материнская плата",
	RoleRAM:         "оперативная память",
	RolePSU:         "блок питания",
	RoleSSD:         "накопитель",
	RoleCase:        "корпус",
}

// coreRoles must be present for a build to make sense (GPU/SSD/case are
// legitimately optional); their absence is reported, not fatal.
var coreRoles = []BuildRole{RoleCPU, RoleMotherboard, RoleRAM, RolePSU}

// BuildIssueKind enumerates the severity of one validator finding. Only
// Incompatible and Insufficient break compatibility; Warning and Missing
// are advisory.
type BuildIssueKind string

const (
	IssueIncompatible BuildIssueKind = "incompatible"
	IssueInsufficient BuildIssueKind = "insufficient"
	IssueWarning      BuildIssueKind = "warning"
	IssueMissing      BuildIssueKind = "missing"
)

// broken reports whether the finding breaks compatibility.
func (k BuildIssueKind) broken() bool {
	return k == IssueIncompatible || k == IssueInsufficient
}

// BuildIssue is one validator finding.
type BuildIssue struct {
	Kind   BuildIssueKind `json:"kind"`
	Detail string         `json:"detail"` // RU, the model quotes it verbatim
}

// BuildReport is the validator's verdict.
type BuildReport struct {
	Compatible bool         `json:"compatible"`
	Issues     []BuildIssue `json:"issues"`
	Summary    string       `json:"summary"`
}

// psuBaseWattage is the system overhead every build adds on top of CPU+GPU
// TDP (motherboard, drives, fans, USB load).
const psuBaseWattage = 150

// psuHeadroomRatio: a PSU below required*1.2 technically fits but has too
// little spare capacity for GPU transient spikes.
const psuHeadroomRatio = 1.2

// caseCompatibility maps a case form factor to the motherboard form factors
// it physically accepts (an ATX case accepts everything smaller).
var caseCompatibility = map[string][]string{
	"ATX":      {"ATX", "mATX", "Mini-ITX"},
	"mATX":     {"mATX", "Mini-ITX"},
	"Mini-ITX": {"Mini-ITX"},
}

// attrString / attrNumber read typed attribute values (nil-safe). Enum
// values travel as strings (the proto oneof arm is string_value).
func attrString(p Product, key string) string {
	if v, ok := p.Attributes[key]; ok && v.Kind == "string" {
		return v.String
	}
	return ""
}

func attrNumber(p Product, key string) (float64, bool) {
	if v, ok := p.Attributes[key]; ok && v.Kind == "number" {
		return v.Number, true
	}
	return 0, false
}

// buildChecker accumulates findings; each rule is one method, so a rule and
// its report stay on one screen.
type buildChecker struct {
	issues []BuildIssue
}

func (c *buildChecker) add(kind BuildIssueKind, format string, args ...any) {
	c.issues = append(c.issues, BuildIssue{Kind: kind, Detail: fmt.Sprintf(format, args...)})
}

func (c *buildChecker) broken() bool {
	for _, iss := range c.issues {
		if iss.Kind.broken() {
			return true
		}
	}
	return false
}

// validatePcBuild checks one role→product mapping against the compatibility
// rules. Same inputs, same verdict — testdata/build_cases.json is the
// shared contract with the Python mirror.
func validatePcBuild(parts map[BuildRole]Product) BuildReport {
	c := &buildChecker{}
	c.checkSocketPair(parts)
	c.checkRamPair(parts)
	c.checkPsuCapacity(parts)
	c.checkGpuFit(parts)
	c.checkCaseFit(parts)
	c.checkMissingCore(parts)

	summary := "Сборка совместима."
	switch {
	case c.broken():
		summary = "Сборка несовместима — перечисляю проблемы."
	case len(c.issues) > 0:
		summary = "Сборка соберётся, но есть замечания."
	}
	return BuildReport{Compatible: !c.broken(), Issues: c.issues, Summary: summary}
}

func (c *buildChecker) checkSocketPair(parts map[BuildRole]Product) {
	cpu, hasCPU := parts[RoleCPU]
	mb, hasMB := parts[RoleMotherboard]
	if !hasCPU || !hasMB {
		return
	}
	cpuSocket, mbSocket := attrString(cpu, "socket"), attrString(mb, "socket")
	switch {
	case cpuSocket == "" || mbSocket == "":
		c.add(IssueWarning, "сокет не указан в характеристиках (%s / %s) — проверьте карточки",
			cpu.SKU, mb.SKU)
	case cpuSocket != mbSocket:
		c.add(IssueIncompatible, "сокет процессора %s (%s) не совпадает с сокетом материнской платы %s (%s)",
			cpu.SKU, cpuSocket, mb.SKU, mbSocket)
	}
}

func (c *buildChecker) checkRamPair(parts map[BuildRole]Product) {
	ram, hasRAM := parts[RoleRAM]
	mb, hasMB := parts[RoleMotherboard]
	if !hasRAM || !hasMB {
		return
	}
	ramType, mbType := attrString(ram, "ram_type"), attrString(mb, "ram_type")
	switch {
	case ramType == "" || mbType == "":
		c.add(IssueWarning, "тип памяти не указан (%s / %s) — проверьте карточки", ram.SKU, mb.SKU)
	case ramType != mbType:
		c.add(IssueIncompatible, "тип памяти %s (%s) не поддерживается платой %s (%s)",
			ram.SKU, ramType, mb.SKU, mbType)
	}
}

func (c *buildChecker) checkPsuCapacity(parts map[BuildRole]Product) {
	psu, hasPSU := parts[RolePSU]
	if !hasPSU {
		return
	}
	required := float64(psuBaseWattage)
	var cpuTDP, gpuTDP float64
	if cpu, ok := parts[RoleCPU]; ok {
		if v, ok := attrNumber(cpu, "tdp_w"); ok {
			cpuTDP, required = v, required+v
		}
	}
	if gpu, ok := parts[RoleGPU]; ok {
		if v, ok := attrNumber(gpu, "tdp_w"); ok {
			gpuTDP, required = v, required+v
		}
	}

	wattage, hasWattage := attrNumber(psu, "psu_w")
	switch {
	case !hasWattage:
		c.add(IssueWarning, "мощность БП %s не указана — проверьте карточку", psu.SKU)
	case wattage < required:
		c.add(IssueInsufficient, "блока питания %s (%g Вт) не хватает: требуется ~%g Вт (CPU %g + GPU %g + %d Вт на систему)",
			psu.SKU, wattage, required, cpuTDP, gpuTDP, psuBaseWattage)
	case wattage < required*psuHeadroomRatio:
		c.add(IssueWarning, "запас блока питания %s (%g Вт) мал: пиковые потребления видеокарты могут его выжать — рекомендуем ~%g Вт",
			psu.SKU, wattage, required*psuHeadroomRatio)
	}
}

func (c *buildChecker) checkGpuFit(parts map[BuildRole]Product) {
	gpu, hasGPU := parts[RoleGPU]
	cs, hasCase := parts[RoleCase]
	if !hasGPU || !hasCase {
		return
	}
	length, hasLength := attrNumber(gpu, "length_mm")
	limit, hasLimit := attrNumber(cs, "gpu_max_mm")
	switch {
	case hasLength && hasLimit && length > limit:
		c.add(IssueIncompatible, "видеокарта %s (%g мм) не влезает в корпус %s (до %g мм)",
			gpu.SKU, length, cs.SKU, limit)
	case !hasLength || !hasLimit:
		c.add(IssueWarning, "длина видеокарты/лимит корпуса не указан (%s / %s) — проверьте карточки",
			gpu.SKU, cs.SKU)
	}
}

func (c *buildChecker) checkCaseFit(parts map[BuildRole]Product) {
	mb, hasMB := parts[RoleMotherboard]
	cs, hasCase := parts[RoleCase]
	if !hasMB || !hasCase {
		return
	}
	boardFF, caseFF := attrString(mb, "form_factor"), attrString(cs, "form_factor")
	if boardFF == "" || caseFF == "" {
		c.add(IssueWarning, "форм-фактор не указан (%s / %s) — проверьте карточки", mb.SKU, cs.SKU)
		return
	}
	for _, allowed := range caseCompatibility[caseFF] {
		if allowed == boardFF {
			return
		}
	}
	c.add(IssueIncompatible, "плата %s (%s) не ставится в корпус %s (%s)",
		mb.SKU, boardFF, cs.SKU, caseFF)
}

func (c *buildChecker) checkMissingCore(parts map[BuildRole]Product) {
	for _, role := range coreRoles {
		if _, ok := parts[role]; !ok {
			c.add(IssueMissing, "%s", "не выбран компонент: "+roleTitles[role])
		}
	}
}

// renderBuildReport is the LLM-facing digest of a verdict.
func renderBuildReport(r BuildReport) string {
	payload, err := json.Marshal(r)
	if err != nil {
		return `{"compatible":false,"issues":[{"kind":"warning","detail":"digest marshal"}]}`
	}
	return string(payload)
}
