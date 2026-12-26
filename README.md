# yashiro-miko

> A mischievous guardian that can raise the alarm but can’t clear a flagged payment.

**yashiro-miko** is a reference project for banks screening payments for fraud. A rules engine scores each transaction. If it flags a payment, an AI agent reviews the evidence and can recommend a higher risk level. **A bank analyst makes the final call on flagged payments.**

We built this project to explore how those decisions fit together. It’s a learning resource and hasn’t been designed for production banking.

## See it in action

`oumi` simulates a bank and lets you follow a payment through the system from the command line. It simulates the AI review too, so the demo runs without paid model calls.

<p align="center">
  <img src="assets/oumi.gif" alt="Terminal demo of oumi simulating a bank transaction and its fraud review">
</p>

### How to run it
* It's suggested to simply copy the repository and run:
```bash
git clone https://github.com/cruddy-inc/yashiro-miko && cd yashiro-miko/services/oumi && go run . help
```
* Available arguments for `go run . example [args] --short/long` are:
  * `yaotose`
  * `tsubaki`
  * `miko`
  * `azami`
  * `oumi`

* Available arguments for `go run . replicate [args] --dry-run` are:
  * `success`
  * `blacklist`
  * `deformed-data`
  * `account-takeover`
  * `persuasion-based`
  * `mule`
  * `direct-prompt-injection`
  * `identity`
  * `rapid-drainage`
  * `suspicious-foreign-jurisdiction`
  * `contradictory-data`

## How a payment gets flagged

`yaotose` normalizes the incoming transaction, looks up the payer’s history with the payee, and evaluates the [YAML rules](services/yaotose/internal/rules/rules.yaml) using `cel-go`. Each matching rule adds its weight to the risk score.

| Total score | Risk level | What happens next |
| ---: | --- | --- |
| 0–39 | `ALLOW` | The bank can continue processing the payment. |
| 40–74 | `STEP_UP` | Pause for review. |
| 75–99 | `HOLD` | Pause for review. |
| 100 or more | `BLOCK` | Pause for review. |

* For example: A payer is on a call while sending €250 to a new payee. That adds 25 points (`R003`). If the recipient’s name also fails to match the IBAN, the active call and name mismatch add another 25 (`R004`). With no other matches, **50 points triggers `STEP_UP`**. Some rules can bypass scoring. If the payer is on a call, remote access is active, and the payee is new, `R001` immediately forces a `HOLD`.

### What the bank receives

Both paths return **HTTP 200**. The response body tells the bank whether to continue.

- **Allowed payments** return the submitted transaction as JSON.
- **Flagged payments** return a message that the payment has stopped. Review continues asynchronously, even for `BLOCK`.

## How the services work together

1. **[`yaotose` opens the case.](https://github.com/cruddy-inc/yashiro-miko/tree/main/services/yaotose)** It uses HMAC to match IBANs and AES-GCM to store them in a recoverable form. For a flagged payment, it records a Protobuf message in the database outbox and publishes it to the Kafka topic `cases.opened`. The message includes the score, matching rules, and transaction details.
2. **[`tsubaki` supplies context.](https://github.com/cruddy-inc/yashiro-miko/tree/main/services/tsubaki)** When `miko` requests more information over gRPC, `tsubaki` decrypts the IBANs and looks up both parties. If one party has no record, it can still return information about the other.
3. **[`miko` reviews the evidence.](https://github.com/cruddy-inc/yashiro-miko/tree/main/services/miko)** The AI agent looks for signs that someone is manipulating the payer. It can recommend escalation, but it can’t release a payment.
4. **[`azami` handles the analyst’s decision.](https://github.com/cruddy-inc/yashiro-miko/tree/main/services/azami)** It consumes `cases.closed` from Kafka and brings the rules and AI assessments together for review. If the analyst approves, `azami` records the transaction. If the analyst refuses, it adds the payee to the blacklist.

The [`oumi demo`](#see-it-in-action) stands in for the bank and mocks `miko`’s part in this flow.

### Background jobs

`tsubaki` also runs four scheduled jobs with River.

| Job | Schedule | Purpose |
| --- | --- | --- |
| [`reroll`](https://github.com/cruddy-inc/yashiro-miko/tree/main/services/tsubaki/internal/jobs/reroll) | Every 30 days | Rotate the key used for HMAC and AES-GCM. |
| [`currency`](https://github.com/cruddy-inc/yashiro-miko/tree/main/services/tsubaki/internal/jobs/currency) | Every 6 hours | Refresh exchange rates in memory. |
| [`cases_opened`](https://github.com/cruddy-inc/yashiro-miko/tree/main/services/tsubaki/internal/jobs/cases_opened) | Every 200 ms | Retry unpublished cases with backoff and move persistent failures to a dead-letter queue. |
| [`cases_closed`](https://github.com/cruddy-inc/yashiro-miko/tree/main/services/tsubaki/internal/jobs/cases_closed) | Every 6 hours | Delete expired closed cases from the database. |

## Why focus on credit transfers?

A scammer posing as a bank employee can talk someone into authorizing a transfer. The payer may pass every identity check while following the scammer’s instructions. That’s why the rules consider signals such as an active call, remote access, and whether the payer has sent money to the recipient before.

The [2025 EBA and ECB report on payment fraud](https://www.ecb.europa.eu/press/intro/publications/pdf/ecb.ebaecb202512.en.pdf) puts the value of fraudulent payments across the European Economic Area at **€4.2 billion in 2024**, up €602 million (17%) from 2023.

### Who bears the losses?

<p align="center">
  <img src="assets/loss_chart.png" alt="Half-yearly fraud losses from 2022 to 2024. Payment service users bear most credit transfer losses.">
</p>

The chart splits losses among payment service providers (PSPs), payment service users (PSUs), and others. The report excludes insurance reimbursements from its calculation of refunds because PSD2 does not treat insurance as fraud prevention.

### How common is fraud by payment value?

<p align="center">
  <img src="assets/fraud_chart.png" alt="Fraudulent payment values by geography and fraud rates by payment method, from the first half of 2022 through the second half of 2024">
</p>

In the second half of 2024, fraud accounted for roughly **0.001% of credit transfer value** and **0.031% of card payment value**. Even with a lower fraud rate, credit transfers accounted for the largest losses in the first chart. The report also found that **payer manipulation** accounted for 74% of fraudulent credit transfer value in 2024, up from 65% in 2023. By transaction count, its share rose from 55% to 71%. That’s the pattern `yashiro-miko` aims to catch.

## How we used AI

We came up with the idea for `yashiro-miko` and designed its architecture. We used AI to polish the documentation, generate the database schema for `oumi` and the YAML rules for `yaotose`, and automate repetitive tasks. AI also helped us write and refactor code, find and fix bugs, and build integration tests. For example, we used it to consolidate database test helpers, separate IBAN hashes from encrypted IBANs in our Protobuf messages, and more.
