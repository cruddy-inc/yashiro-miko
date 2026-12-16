from pydantic import BaseModel, Field

class YaotoseData(BaseModel):
    rules: list[str] = Field(default_factory=list)
    weight: int


class CurrentTransactionInfo(BaseModel):
    segment: str
    untrusted_memo: str | None = None
    original_currency: str
    amount_eur_minor: int
    active_phone_call: bool
    remote_access_detected: bool


class PayerToPayeeInteraction(BaseModel):
    known_payee: bool
    n_payments: int | None = None
    max_amount_sent_minor: int | None = None
    transactions_within_1_hour: int
    amount_sent_within_1_hour_minor: int
    transactions_within_24_hour: int
    amount_sent_within_24_hour_minor: int
    first_transaction_unix: int | None = None
    last_transaction_unix: int | None = None
    same_bank: bool | None = None
    different_countries: bool


class CaseOpened(BaseModel):
    case_id: str
    tenant_id: str
    payer_iban_hash: str
    payee_iban_hash: str
    yaotose_decision: str
    rules_fired: YaotoseData
    current_transaction_info: CurrentTransactionInfo
    payer_to_payee_interaction: PayerToPayeeInteraction
    kafka_topic: str
    kafka_case: bytes
