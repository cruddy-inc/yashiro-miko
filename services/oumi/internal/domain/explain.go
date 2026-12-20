package domain

var ExplainShort = map[string]string{
	"yaotose": `🐣 A service that processes a transfer request and decides whether to allow it.
- 🐤 If the decision is "ALLOW", it writes the original request body to the ResponseWriter, allowing the transaction to continue without involving yashiro-miko.
- 🐥 Otherwise, it enriches the payload with additional information and publishes it to the Kafka topic "cases.opened" using Protocol Buffers.`,

	"miko": ``,

	"tsubaki": `🌸 A service that runs background jobs using River.`,

	"azami": `🪻 A service that polls the Kafka topic "cases.closed" and provides the final evaluation to analysts through the frontend.`,

	"oumi": `🐟 A Cobra CLI simulator that runs end-to-end transfer scenarios against yashiro-miko using testcontainers.`,
}

var ExplainLong = map[string]string{
	"yaotose": `🐣 A service that processes a transfer request through several stages:

  1. Encrypts the IBAN.
  2. Checks whether the payee is blacklisted.
  3. Retrieves additional information to enrich the final evaluation.
  4. Evaluates the request using go-cel, with a simple YAML file serving as the rule engine.

  - 🐤 If the decision is "ALLOW":
      - Marshals the original, unchanged request body.
      - Writes it to the ResponseWriter, making the transaction proceed as if yashiro-miko had never been involved.

  - 🐥 If the decision is not "ALLOW":
      - Closes the request through the ResponseWriter with a message informing the user that their transaction is on hold due to suspicious activity.
      - Decrypts the secret key and uses it to encrypt the IBANs with AES-GCM.
      - This allows tsubaki to later decrypt the IBANs and retrieve data from the real database.
      - Creates the Kafka payload and inserts the transaction into PostgreSQL with a status of "PENDING".

      - 🥚 If publishing to Kafka fails:
          - tsubaki handles retrying through an outbox pattern.
          - It uses a backoff strategy and marks entries as dead-lettered when appropriate.

      - 💛 If publishing to Kafka succeeds:
          - Updates the transaction status in PostgreSQL to "SENT".`,

	"miko": ``,

	"tsubaki": `🌸 A service that runs background jobs through River and performs several tasks:

  1. 🍡 Currency updates:
      - Uses an atomic.Pointer to safely update a Currency structure.
      - Fetches exchange rates from the Frankfurter API and stores them in the Currency structure.
      - Makes the latest rates available to yaotose, allowing it to compare transaction amounts against current exchange rates.

  2. 🍬 Kafka retries:
      - Retrieves all Kafka outbox entries with a status of "PENDING".
      - Attempts to republish them to Kafka.
      - On failure, updates the retry timeout and retry count.
      - Once an entry reaches 15 or more retry attempts, marks it as "DEAD".
      - This prevents repeatedly retrying entries that are likely malformed or otherwise problematic, rather than failures caused by Kafka itself.

  3. 🍰 Key rotation:
      - Retrieves the current secret key from an *Reroll structure using atomic.Pointer.Load().
      - If no key is present, generates and stores a temporary value that becomes the previous key when a new key is added.
      - Stores the resulting values in AWS SSM.

  4. 🧁 Closed-case cleanup:
      - Deletes "cases.closed" records in PostgreSQL that are older than 3 days.
      - Keeps resolved or defective cases separate from active cases.`,

	"azami": `🪻 A service that polls the Kafka topic "cases.closed", retrieves completed cases, and delivers the final evaluation to analysts through the frontend.`,
}
