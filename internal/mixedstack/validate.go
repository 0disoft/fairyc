package mixedstack

import (
	"encoding/hex"
	"fmt"
	"strings"
)

type Event struct {
	Kind   string  `json:"kind"`
	Values []int64 `json:"values"`
}
type Observation struct {
	Case              string  `json:"case"`
	Profile           string  `json:"profile"`
	Toolchain         string  `json:"toolchain"`
	FairySourceSHA256 string  `json:"fairySourceSHA256"`
	GeneratedCSHA256  string  `json:"generatedCSHA256"`
	CompanionSHA256   string  `json:"companionSourceSHA256"`
	ImageSHA256       string  `json:"imageSHA256"`
	CallerSHA256      string  `json:"callerSHA256"`
	CalleeSHA256      string  `json:"calleeSHA256"`
	RuntimeFunctions  int     `json:"runtimeFunctions"`
	Exit              int32   `json:"exit"`
	TrapCode          uint8   `json:"trapCode"`
	TrapCategory      string  `json:"trapCategory"`
	TrapControlHex    string  `json:"trapControlHex"`
	Trace             []Event `json:"trace"`
}

func Validate(row Observation) error {
	fail := func() error { return fmt.Errorf("invalid mixed-stack observation %s/%s", row.Case, row.Profile) }
	if row.Profile != "low" && row.Profile != "optimized" || row.Toolchain == "" || row.RuntimeFunctions <= 0 {
		return fail()
	}
	for _, digest := range []string{row.FairySourceSHA256, row.GeneratedCSHA256, row.CompanionSHA256, row.ImageSHA256, row.CallerSHA256, row.CalleeSHA256} {
		data, err := hex.DecodeString(digest)
		if err != nil || len(data) != 32 || digest != strings.ToLower(digest) {
			return fail()
		}
	}
	success := row.Case == "walk-and-c-boundary-catch"
	early := row.Case == "callback-trap-no-unwind"
	if !success && !early && row.Case != "reject-handler-address" && row.Case != "reject-handler-data" && row.Case != "reject-caller-stack" {
		return fail()
	}
	if success {
		if row.Exit != 42 || row.TrapCode != 0 || row.TrapCategory != "" || row.TrapControlHex != "" {
			return fail()
		}
	} else {
		control, err := hex.DecodeString(row.TrapControlHex)
		if err != nil || len(control) == 0 || control[0] != 6 || row.Exit != 134 || row.TrapCode != 6 || row.TrapCategory != "assertion-failed" {
			return fail()
		}
	}
	kinds := []string{"callback", "frame", "frame", "frame", "handler", "result"}
	if success {
		kinds = []string{"callback", "frame", "frame", "frame", "handler", "frame", "result"}
	}
	if early {
		kinds = []string{"callback"}
	}
	if len(row.Trace) != len(kinds) {
		return fail()
	}
	stage := int64(0)
	var previousSP int64
	for i, event := range row.Trace {
		v := event.Values
		if event.Kind != kinds[i] {
			return fail()
		}
		switch event.Kind {
		case "callback":
			input := int64(40)
			if early {
				input = 13
			}
			if len(v) != 3 || v[0] <= 0 || v[1] != input || v[2] != 1 {
				return fail()
			}
		case "frame":
			if len(v) != 3 || v[0] != stage || v[1] <= 0 || v[2] <= previousSP {
				return fail()
			}
			stage++
			previousSP = v[2]
		case "handler":
			if len(v) != 9 {
				return fail()
			}
			for _, value := range v {
				if value <= 0 {
					return fail()
				}
			}
			handlerDelta, dataDelta, stackDelta := int64(0), int64(0), int64(0)
			switch row.Case {
			case "reject-handler-address":
				handlerDelta = 1
			case "reject-handler-data":
				dataDelta = 4
			case "reject-caller-stack":
				stackDelta = 8
			}
			if v[1]-v[0] != handlerDelta || v[3]-v[2] != dataDelta || v[4] != v[5] || v[7]-v[6] != stackDelta {
				return fail()
			}
		case "result":
			result := int64(-99)
			if success {
				result = 41
			}
			if len(v) != 4 || v[0] != result || v[1] != 1 || v[2] != 1 || v[3] != 1 {
				return fail()
			}
		}
	}
	return nil
}
func ValidateMatrix(rows []Observation) error {
	if len(rows) != 10 {
		return fmt.Errorf("mixed-stack receipt requires ten executions")
	}
	seen := make(map[string]bool)
	for _, row := range rows {
		if err := Validate(row); err != nil {
			return err
		}
		key := row.Case + "/" + row.Profile
		if seen[key] {
			return fmt.Errorf("duplicate mixed-stack case %s", key)
		}
		seen[key] = true
	}
	return nil
}
