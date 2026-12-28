# ADR-142: Bound Application Documents and Retained History

**Date:** 2026-12-28
**Status:** Accepted

## Context

Issue #4402 needs bot data that survives a restart. The store must distinguish the owning account from the application. A live-byte limit does not bound an append-only log: repeated replacement of one 4 KiB value can add about 120 GiB each year. Create/delete loops have the same problem.

## Decision

Use encrypted private `ApplicationDocumentChangedEvent` facts in `EVT`, following ADR-033. Keep ownership and application identity as separate fields. Initially the authenticated bot account supplies both. Neither the API key ID nor its verifier identifies the application.

Serialize all keys and usage counters of a bot on `evt.application_storage.{owner}.application_document_changed`. Conditional revisions and quotas use the same projection snapshot and subject OCC guard. An OCC retry repeats authorization, quota checks and event construction. A stale document revision returns a conflict instead of replaying a replacement against a newer document.

The cold-replay projection keeps a keyed digest and the latest sequence, revision and size for each live document. It retains no plaintext or ciphertext. Hydration reads exact events and decrypts at the read boundary. The first account PII key derives stable, domain-separated lookup digests across later content-key rotations. Historical encryption keys remain governed by the existing account-erasure lifecycle.

Keep older payloads encrypted in the log after replacement and deletion. Bound history separately from live storage with lifetime byte and write allowances and a daily byte allowance. Charge encoded protobuf size plus a conservative 512-byte broker allowance. Count deletes, and never refund those counters. Permit final deletes even at a limit; the live document limit bounds that excess. FDR-076 defines the initial limits. An account-erasure fact drops the namespace index and permanently rejects later facts for that owner. Key shredding makes retained ciphertext unreadable without rewriting EVT.

Use ADR-131 shared request and mutation buckets keyed by bot account, not by key or credential. Each bucket also has its existing per-replica capacity gate. Permission and account state use the stable request-time authorization policy of ADR-087. A returned read rechecks that state after decryption.

## Consequences

- One bot with one updated key keeps one reference in each replica, regardless of update count. Each additional live key adds one bounded reference.
- Replay and backups still process historical ciphertext. Their payload cost is bounded by the lifetime allowance, the write-count limit and at most 128 final delete facts. A daily allowance also bounds the growth rate.
- An exhausted lifetime allowance cannot be reset by deletion or key rotation. This intentionally limits the first storage implementation. Configurable budgets or physical compaction require a later decision.
- The targeted replay benchmark reports encoded payload bytes, billed history bytes and an approximate projection size for 1,000 changes to one 4 KiB document. It measures projection work only, not a production NATS backup or network replay.
- No new NATS resource, retention mutation, background worker or backup inclusion rule is required. Existing EVT backup and account encryption policy apply.

## Related

- [FDR-076](../fdr/FDR-076-application-storage.md)
- [ADR-007](ADR-007-per-user-encryption-with-crypto-shredding.md)
- [ADR-033](ADR-033-event-sourced-state-with-projections.md)
- [ADR-087](ADR-087-request-time-authorization-with-aggregate-occ.md)
- [ADR-131](ADR-131-shared-rate-limiter.md)
