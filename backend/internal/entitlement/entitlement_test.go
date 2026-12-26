package entitlement

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestState(t *testing.T) {
	t.Parallel()
	ends := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	grace := ends.AddDate(0, 0, 14)
	for name, c := range map[string]struct {
		status string
		now    time.Time
		want   State
	}{
		"trial":                {"trialing", ends.Add(-time.Second), Trial},
		"paid":                 {"active", ends.Add(-time.Second), Active},
		"just over":            {"active", ends, Grace},
		"trial over":           {"trialing", ends, Grace},
		"end of grace":         {"active", grace.Add(-time.Second), Grace},
		"over":                 {"active", grace, Ended},
		"bill not paid":        {"past_due", ends.Add(-time.Hour), Grace},
		"bill never paid":      {"past_due", grace, Ended},
		"suspended by us":      {"suspended", ends.Add(-time.Hour), Ended},
		"cancelled in between": {"cancelled", ends.Add(-time.Hour), Ended},
	} {
		if got := state(c.status, ends, grace, c.now); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestExamplePlansAreValid(t *testing.T) {
	t.Parallel()
	file, err := os.Open("../../cmd/provision/plans.example.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close() //nolint:errcheck // Only read from.
	plans, err := ReadPlans(file)
	if err != nil || len(plans) != 3 {
		t.Fatalf("%d plans, %v", len(plans), err)
	}
}

func TestReadPlansSaysWhatIsWrong(t *testing.T) {
	t.Parallel()
	_, err := ReadPlans(strings.NewReader(`[{"code":"Big","name":"","monthly_price":"1,000","currency":"inr",
		"entitlements":{"max_employees":5,"max_gate":1,"advanced_reports":7}}]`))
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"code must", "name is", "monthly_price", "currency", `"max_gate" is not`, "advanced_reports must be", "max_gates is missing"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q is missing in: %v", want, err)
		}
	}
	for _, text := range []string{`[{"entitlements":{"max_gates":-1}}]`, `[{"entitlements":{"max_gates":"2"}}]`, `[{"limits":{}}]`} {
		if _, err := ReadPlans(strings.NewReader(text)); err == nil {
			t.Errorf("%s was accepted", text)
		}
	}
}

func TestReadExceptions(t *testing.T) {
	t.Parallel()
	values, err := readExceptions([]string{"max_gates=12", "max_employees=unlimited", "custom_branding=true"})
	if err != nil || *values[Gates] != 12 || values[Employees] != nil || *values[CustomBranding] != 1 {
		t.Errorf("%v, %v", values, err)
	}
	for _, text := range []string{"max_gates", "max_gates=", "max_gates=null", "gates=1", "custom_branding=unlimited", "max_gates=-1"} {
		if _, err := readExceptions([]string{text}); err == nil {
			t.Errorf("%s was accepted", text)
		}
	}
}
