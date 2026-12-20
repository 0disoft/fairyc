package hir

// BoundaryEvidence records source obligations. A foreign declaration is
// a premise, never evidence that a particular C implementation honors it.
type BoundaryEvidence struct {
	Relations []ResultRelation   `json:"relations"`
	Target    string             `json:"target"`
	Contracts []BoundaryContract `json:"contracts"`
}

type ResultRelation struct {
	Function string `json:"function"`
	Path     string `json:"path"`
	Parents  []int  `json:"parents,omitempty"`
	Origin   string `json:"origin,omitempty"`
}

type BoundaryContract struct {
	Parameters []string       `json:"parameters"`
	Result     string         `json:"result"`
	Symbol     string         `json:"symbol"`
	Link       string         `json:"link"`
	Source     string         `json:"source"`
	Reason     string         `json:"reason,omitempty"`
	Rules      []BoundaryRule `json:"rules"`
}

type BoundaryRule struct {
	Slot       int    `json:"slot"`
	Path       string `json:"path"`
	Condition  string `json:"condition"`
	Obligation string `json:"obligation"`
	Release    string `json:"release,omitempty"`
}

func BoundaryRules(c OwnershipContract, release string) []BoundaryRule {
	rules := []BoundaryRule{}
	for i, m := range c.Slots {
		if m == "" {
			continue
		}
		path := "parameter"
		if i == len(c.Slots)-1 {
			path = "result"
		}
		rule := BoundaryRule{Slot: i, Path: path, Condition: "always", Obligation: string(m)}
		if m.Acquires() {
			rule.Release = release
		}
		if m.OnSuccess() {
			rule.Condition = "status-zero"
			failure := BoundaryRule{Slot: i, Path: path, Condition: "status-nonzero", Obligation: "unchanged"}
			if m.Consumes() {
				rule.Obligation = "consume"
			} else {
				rule.Obligation = "out_owned"
				failure.Obligation = "empty"
			}
			rules = append(rules, rule, failure)
		} else {
			rules = append(rules, rule)
		}
	}
	return rules
}
