# FDR-076: Application Storage

**Status:** Experimental
**Last reviewed:** 2026-12-28

## Behavior

Bots can keep small JSON documents on their Chatto server. The application defines their meaning. The server enforces access, revisions and resource limits. Clients discover support through `applicationStorage` in `ServerDiscoveryService.ListFeatures`.

Each document has an owning account and an application identity. In this first phase, both are the authenticated bot account ID. The application identity comes from a validated bot API key. It does not change when a key is replaced or the human owner changes. A caller cannot select another application. Human sessions, OAuth clients and incoming webhooks cannot use document operations. Bot owners and bot managers can issue API keys under FDR-038, so they can act with the bot's authority. Storage does not hide bot data from those managers.

The server permission `storage.use` has no default or upgrade grant. A bot needs an explicit server-scope allow, within its current human owner's authority. Permission loss, deactivation and account erasure deny access. Bot managers can read usage metadata without reading document keys or values. Operators disable access through the existing permission controls or account deactivation.

`ApplicationStorageService` provides get, put, delete, prefix listing and usage reads. Keys are case-sensitive UTF-8 strings without control characters. Prefix matching is literal. Lists use live offset pages in bytewise key order, with a default of 20 and maximum of 100 rows. Concurrent writes can move rows between pages.

A put with an empty revision creates only. A replacement must name the current opaque revision. A delete requires a revision; an absent key succeeds, but a changed or recreated key returns a conflict. A missing get returns `NOT_FOUND`. Conflicts return `ABORTED`. After an uncertain write, applications read and reconcile. They must not retry against a newer revision without checking application intent. `@chatto/client` exposes these calls through `applicationStorage()` on stateless APIs and live servers.

## Limits

Limits apply to all keys and credentials of one bot together:

| Resource                   | Limit                                           |
| -------------------------- | ----------------------------------------------- |
| Key                        | 128 UTF-8 bytes                                 |
| JSON value                 | 16 KiB                                          |
| Live documents             | 128                                             |
| Live key and JSON bytes    | 1 MiB                                           |
| Retained history allowance | 64 MiB                                          |
| Lifetime writes            | 65,536                                          |
| Daily write allowance      | 1 MiB per UTC day                               |
| Requests                   | 10 per second, burst 40, shared across replicas |
| Mutations                  | 1 per second, burst 20, shared across replicas  |

History accounting charges each stored protobuf plus 512 bytes for broker metadata. Deletes increase history accounting but free live quota. Deletes remain available when a history allowance is exhausted. At most 128 final tombstones can exceed that allowance. A put cannot refund history through replacement, deletion, a new key or a new API key. At a lifetime limit, the application stops adding data; it must not create replacement bots to bypass the operator's resource policy.

Rate limits return `RESOURCE_EXHAUSTED` with the existing retry information. Quota limits return `RESOURCE_EXHAUSTED`. Operators can inspect all counters and limits through `GetUsage`. No content is returned. These initial limits are fixed server policy, not per-client settings.

## Retention and recovery

The server encrypts the key and JSON together under the owning account's encryption keys. It keeps encrypted changes in `EVT`; updates and deletes do not physically remove older ciphertext. A separate keyed digest permits lookup without plaintext keys in the projection. Account erasure removes the live index and destroys the keys for all versions. Normal data backups contain ciphertext and wrapped keys, but exclude the key encryption keys, as defined in ADR-007. Separate key exports and older backups remain subject to the operator's retention policy.

This is server-side encryption, not end-to-end encryption. Operators with the required key material can read the data. The application must not treat this store as a secret vault.

Each bot has one write lane. Optimistic concurrency checks protect revisions and all quotas across replicas. A writer waits for its projection before returning. Reads obtain the current namespace position and recheck authorization after decryption. Cold replay restores the latest references and usage counters without decrypting document payloads.

The example Poll Bot defaults to one server document per poll, including setup state and its duplicate guard. Its local SQLite database stays in memory. It saves a vote before publishing results. A failed or uncertain save stops further saves until restart. Restart reads server documents and rebuilds views. Set `POLL_BOT_DB` to retain the separate disk-backed demonstration mode; there is no automatic migration between modes. A poll must fit in the per-document limit. Lost realtime interactions cannot be reconstructed from storage.

## Follow-up work

User-owned namespaces, delegated OAuth application access, GenUI application grants, cross-account queries, and configurable retention budgets need separate decisions. They do not grant access through this API.

## Related

- [Issue #4402](https://github.com/chattocorp/chatto/issues/4402)
- [ADR-142](../adr/ADR-142-bounded-application-documents.md)
- [FDR-038](FDR-038-bot-accounts.md)
- [ADR-131](../adr/ADR-131-shared-rate-limiter.md)
