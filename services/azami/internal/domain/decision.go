package domain

type Decision struct {
	CaseID  string `json:"case_id"`
	Payload []byte `json:"payload"`
}
