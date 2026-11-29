package domain

type GeneralSection struct {
	CaseID        string `json:"case_id"`
	AlertID       string `json:"alert_id"`
	TransactionID string `json:"transaction_id"`
	TenantId      string `json:"tenant_id"`
	PayerIbanHash string `json:"payer_iban_hash"`
	PayeeIbanHash string `json:"payee_iban_hash"`
	FinalDecision string `json:"final_decision"`
	Risk          string `json:"risk"`
	DecidedAt     string `json:"decided_at"`
}

type YaotoseSection struct {
	Decision       string   `json:"decision"`
	TriggeredRules []string `json:"triggered_rules"`
	DecidedAt      string   `json:"decided_at"`
}

type MikoSection struct {
	Decision        string   `json:"decision"`
	ScamTypologies  []string `json:"scam_typologies"`
	Confidence      float32  `json:"confidence"`
	Explanation     string   `json:"explanation"`
	Evidence        []string `json:"evidence"`
	Playbooks       []string `json:"playbooks"`
	Recommendations []string `json:"recommendations"`
	DecidedAt       string   `json:"decided_at"`
}

type AnalystCaseResponse struct {
	Status  string         `json:"status"`
	General GeneralSection `json:"general"`
	Yaotose YaotoseSection `json:"yaotose"`
	Miko    MikoSection    `json:"miko"`
}
