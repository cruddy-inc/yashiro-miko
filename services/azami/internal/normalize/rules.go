package normalize

var ruleTerms = map[string]string{
	"R001": "Coached Remote-Access Scam",
	"R002": "Remote-Access Tool Open",
	"R003": "Active Call + New Payee",
	"R004": "Active Call + Payee Name Mismatch",
	"R005": "First-Time Payee + Name Mismatch",
	"R006": "Large First-Time Transfer",
	"R007": "Very Large First-Time Transfer",
	"R008": "Known-Payee Amount Spike",
	"R009": "Test-Then-Drain Burst",
	"R010": "1-Hour Velocity Burst",
	"R011": "Rapid 1-Hour Drain",
	"R012": "Heavy 24-Hour Velocity",
}

func MatchRules(rules []string) []string {
	matched := make([]string, 0, len(rules))

	for _, r := range rules {
		if term, ok := ruleTerms[r]; ok {
			matched = append(matched, term)
		}
	}

	return matched
}
