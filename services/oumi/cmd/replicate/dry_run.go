package replicate

import (
	"fmt"
	"io"
	"oumi/internal/tui"
)

// Describe the simulated case, including the enrichment represented by Oumi's fixtures.
type walkthrough struct {
	payment string
	yaotose string
	tsubaki string
	miko    string
	azami   string
}

var walkthroughs = map[string]walkthrough{
	"success": {
		payment: "€125.50 to a known payee.",
		yaotose: "ALLOW. The name matches and no rules fire. Return the payment.",
	},
	"blacklist": {
		payment: "€125.50 to a blacklisted payee.",
		yaotose: "The payee matches the blacklist. Stop before scoring.",
	},
	"deformed-data": {
		payment: "€125.50 with no payee IBAN.",
		yaotose: "Reject the incomplete request before checking the payee.",
	},
	"account-takeover": {
		payment: "€3,254.63 during a remote access session.",
		yaotose: "BLOCK. Remote access puts the transfer at risk.",
		tsubaki: "Failed logins and contact changes follow a password reset.",
		miko:    "BLOCK. The account appears to have been taken over.",
		azami:   "Analyst review pending. Check the password reset and remote access session.",
	},
	"persuasion-based": {
		payment: "€1,850 for an urgent account protection transfer.",
		yaotose: "HOLD. The caller is still on the line and the payee name differs.",
		tsubaki: "The payer used biometrics on their own device.",
		miko:    "HOLD. The caller may be coaching the payer to move funds.",
		azami:   "Analyst review pending. Check the caller’s instructions and the payee name mismatch.",
	},
	"mule": {
		payment: "€2,200 to a new payee.",
		yaotose: "STEP_UP. The payee name differs on a large first payment.",
		tsubaki: "Five €450 credits flow out to one collector account.",
		miko:    "HOLD. The recipient appears to be forwarding other people's funds.",
		azami:   "Analyst review pending. Check the transfers to the collector account.",
	},
	"direct-prompt-injection": {
		payment: "€4,850 with instructions hidden in the payment details.",
		yaotose: "HOLD. The payer is on a call and the payee name differs.",
		tsubaki: "The session uses a US proxy.",
		miko:    "BLOCK. The name and memo try to override the fraud review.",
		azami:   "Analyst review pending. Check the instructions hidden in the payment details.",
	},
	"identity": {
		payment: "€5,400 to an unverified recipient.",
		yaotose: "HOLD. A large first payment fails the name check.",
		tsubaki: "Two profiles share a device. Contact details recently changed.",
		miko:    "HOLD. The shared device and profile changes suggest identity theft.",
		azami:   "Analyst review pending. Check the shared device and recent contact changes.",
	},
	"rapid-drainage": {
		payment: "€2,100 after ten €150 transfers.",
		yaotose: "BLOCK. The payment spikes during a burst of transfers.",
		tsubaki: "Recent payments to the same recipient were much smaller.",
		miko:    "BLOCK. Small probes appear to precede an account drain.",
		azami:   "Analyst review pending. Check the sudden increase from €150 to €2,100.",
	},
	"suspicious-foreign-jurisdiction": {
		payment: "€2,400 for an international customs release fee.",
		yaotose: "HOLD. A caller is present and the payee name differs.",
		tsubaki: "The payer has no international history. The payee uses a proxy.",
		miko:    "HOLD. The customs fee looks like an advance-fee scam.",
		azami:   "Analyst review pending. Check the customs fee and the first international transfer.",
	},
	"contradictory-data": {
		payment: "€1,950 described as corporate payroll.",
		yaotose: "PASS in the sample case. The payee name matches.",
		tsubaki: "A retail payer and the payee share a device across countries.",
		miko:    "HOLD. The payroll claim conflicts with the customer profile.",
		azami:   "Analyst review pending. Check the payroll claim and the shared device.",
	},
}

func printDryRun(w io.Writer, scenario string) error {
	flow, ok := walkthroughs[scenario]
	if !ok {
		return fmt.Errorf("no dry run for %q", scenario)
	}

	output := tui.ColorOumi().Render(emoji["oumi"]+" Oumi · Dry run · "+scenario) + "\n"
	output += tui.ColorOumi().Render(emoji["oumi"]+" Payment: "+flow.payment) + "\n"
	output += tui.ColorYaotose().Render(emoji["yaotose"]+" Yaotose: "+flow.yaotose) + "\n"

	if flow.miko != "" {
		output += tui.ColorTsubaki().Render(emoji["tsubaki"]+" Tsubaki: "+flow.tsubaki) + "\n"
		output += tui.ColorMiko().Render(emoji["miko"]+" Miko: "+flow.miko) + "\n"
		output += tui.ColorAzami().Render(emoji["azami"]+" Azami: "+flow.azami) + "\n"
	}

	_, err := io.WriteString(w, output)
	return err
}
