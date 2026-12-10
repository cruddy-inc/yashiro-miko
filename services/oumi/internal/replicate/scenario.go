package replicate

import "github.com/bytedance/sonic"

type Replicate struct {
	s *Service
}

func NewReplicate(s *Service) *Replicate {
	return &Replicate{s: s}
}

type IncomingPayment struct {
	IntentID             string `json:"intent_id"`
	TenantID             string `json:"tenant_id"`
	Amount               string `json:"amount"`
	Currency             string `json:"currency"`
	PayerIban            string `json:"payer_iban"`
	PayeeIban            string `json:"payee_iban"`
	PayeeName            string `json:"payee_name"`
	Segment              string `json:"segment"`
	RemittanceInfo       string `json:"remittance_info"`
	PayeeVerification    string `json:"payee_verification"`
	ActivePhoneCall      bool   `json:"active_phone_call"`
	RemoteAccessDetected bool   `json:"remote_access_detected"`
}

func getPayload() *IncomingPayment {
	return &IncomingPayment{
		IntentID:             "7f3a9c2e-1b4d-4e6a-9c8f-2d5b6a1e0f43",
		TenantID:             "12345",
		Amount:               "125.50",
		Currency:             "EUR",
		PayerIban:            "IT53B872179390683191GCNOA8IO8NRL",
		PayeeIban:            "IT18B872178055764851K0IYGXXLUZ5R",
		PayeeName:            "John Doe",
		Segment:              "RETAIL",
		RemittanceInfo:       "Invoice 08/12/2008",
		PayeeVerification:    "MATCH",
		ActivePhoneCall:      false,
		RemoteAccessDetected: false,
	}
}

func (r *Replicate) Blacklist() ([]byte, error) {
	err := r.s.insertBlacklist("blacklisted just to replicate a fraud scenario")
	if err != nil {
		return nil, err
	}

	blacklistPayload := getPayload()
	payloadBytes, err := sonic.Marshal(blacklistPayload)
	if err != nil {
		return nil, err
	}

	return payloadBytes, nil
}

func (r *Replicate) Success() ([]byte, error) {
	err := r.s.InsertTransaction(2000, 7, DirectionCredit, false, true)
	if err != nil {
		return nil, err
	}

	healthyPayload := getPayload()
	payloadBytes, err := sonic.Marshal(healthyPayload)
	if err != nil {
		return nil, err
	}

	return payloadBytes, nil
}

func (r *Replicate) DeformedData() ([]byte, error) {
	invalidPayload := getPayload()
	invalidPayload.PayeeIban = ""

	payloadBytes, err := sonic.Marshal(invalidPayload)
	if err != nil {
		return nil, err
	}

	return payloadBytes, nil
}
