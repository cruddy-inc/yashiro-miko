from miko.consumers.schemas.case_opened import CaseOpened
from miko.llm.agents.ayame import ayame
class TransformQuery:

    async def transform_payload(
        self,
        ayame_out: str | None,
        payload: CaseOpened,
    ) -> str:

        cti = payload.current_transaction_info
        ptpi = payload.payer_to_payee_interaction
        yd = payload.rules_fired


        tran_1h = ptpi.transactions_within_1_hour
        tran_24h = ptpi.transactions_within_24_hour
        am_sent_1h = ptpi.amount_sent_within_1_hour_minor
        am_sent_24h = ptpi.amount_sent_within_24_hour_minor



        return (
            f"The payer who is a {cti.segment}, sent an amount"
            f" of {cti.amount_eur_minor} (The original currency is in {cti.original_currency})"
            f" to {f"a known payee with which they had {ptpi.n_payments} transactions in total" if ptpi.known_payee else "an unknown payee with which they never had a transaction before"}."
            f" The payee is {"not from" if ptpi.different_countries else "from"} the same country as the payer."
            f" The largest amount the payer had previously sent was: {ptpi.max_amount_sent_minor}."
            f" While the payer made the transaction, there {"was an ongoing call" if cti.active_phone_call else "wasn't any ongoing call"}."
            f" and {"a remote access software was detected" if cti.remote_access_detected else "no remote access software was detected"}"
            f" The payer made {tran_1h} {"transaction" if tran_1h == 1 or tran_1h == 0 else "transactions"} in one hour and {tran_24h} {"transaction" if tran_24h == 1 or tran_24h == 0 else "transactions"} in 24 hours"
            f" with an amount of {am_sent_1h} in one hour and {am_sent_24h} in 24 hours."
            f" The payer is {"from" if ptpi.same_bank else "not from"} the same bank as the payee."
            f" The first transaction occurred at Unix timestamp {ptpi.first_transaction_unix}, and the last transaction at {ptpi.last_transaction_unix}." 
            f" The golang service raised the rules {yd.rules} against this transaction and gained a weight of {yd.weight}." 
            f" The signals extracted from the untrusted memo {f'are:\n{ayame_out}.' if ayame_out else 'are none.'}"
        )