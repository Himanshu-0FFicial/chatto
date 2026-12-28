# Poll Bot

This example uses the public `@chatto/client` API and one realtime connection.
It needs no AI service, callback server or frontend changes. Only the bot uses
server storage. Chatto keeps the latest shared and personal views.

## Run

1. Use a Chatto server and client with `genui` support. Older clients
   can show this example's UI-only reply as a deleted message.
2. Create a dedicated bot account (for example `pollbot`) and an API key.
   Add the bot to the room. Grant it `message.read`, `message.post-in-thread`
   and `genui.publish`. Its owner must also have those permissions in the
   room. Use `room.list` and `room.join` if needed to find and join the room.
   Voters need membership and read access. They need no GenUI grant.
3. Put these settings in `examples/poll-bot/.env`. Protect the file and
   any optional database directory. The configured server receives the bot host's
   IP address, key and requests.

```dotenv
POLL_BOT_URL=https://chat.example
POLL_BOT_API_KEY=replace-with-the-bot-key
```

From the repository root with the repository's mise tools installed, run

```sh
mise x -- pnpm install --frozen-lockfile
mise x -- pnpm --filter @chatto/example-poll-bot start
```

Wait for `Poll Bot ready`. Use one process per server and bot. By default, poll data lives in the bot account on the server. Grant `storage.use` to the bot within its human owner's permissions. The server must advertise `applicationStorage` support. Set `POLL_BOT_DB=polls.sqlite` to use a separate local SQLite file instead. Existing local data is not migrated automatically.

## Try it with two people

1. Alice sends `@pollbot` by itself. Use the actual bot login.

2. Open the thread as Alice and Bob. Only Alice sees the setup form.
   Enter a question, Pizza and Sushi. Select **Add option** and enter
   Burgers. Only **Create poll** sends the entries to the bot and publishes
   the question and choices in the same reply. **Cancel** retracts it.
   The original one-line syntax also works (`@pollbot Lunch? | Pizza | Sushi`).
3. Alice chooses Pizza. She sees the counts and her choice. Bob still sees
   only the voting buttons. Bob chooses Sushi. Both see one vote for each
   and their own choice.
4. Alice selects **Change vote**. Her vote still counts. **Cancel** returns
   to current results. Choosing Burgers replaces her vote for Pizza. No
   click posts a new message.
5. Reload both clients. Stop the bot. Results stay visible, but a click can
   time out without confirmation. Restart with the same bot account and storage mode. Check
   that a new vote change preserves both votes. Delete the reply as a
   moderator and check that both sets of controls disappear.

Use 2–10 distinct choices of at most 80 Unicode characters each. The JSON
array of the question and choices must fit in 600 UTF-8 bytes. The example
stops accepting new voters at 24 to bound the size of each update. Existing
voters can still change their votes.

If a voter leaves or deletes their account, their vote still counts.
Their user ID and choice stay in the poll document until the poll is removed. Older server versions of a document remain encrypted in history until the bot account is erased.
The bot normally publishes all results together. When Chatto denies a
batch, the bot splits it to skip inaccessible recipients. Remaining voters
can then see updates at slightly different times.

## Storage and recovery

The default store keeps one server document per poll, including its setup, votes, editing state and handled interaction IDs. Local SQLite holds only the working copy in memory. The bot saves each changed document with its last revision before publishing views. A restart loads the server documents and rebuilds the views. A failed or uncertain save stops later saves until restart; the bot never overwrites a newer revision blindly.

The bot knows how each person voted. Server encryption is not end-to-end encryption. Operators with the required encryption keys can read the documents. Each poll must fit within the server's 16 KiB document limit, and all polls share the bot's live, daily and lifetime history allowances. A quota error requires operator review or removal of live polls as applicable. Removing a poll does not refund history allowance. See [FDR-076](../../docs/fdr/FDR-076-application-storage.md).

Chatto sends clicks over realtime without a permanent callback history. A lost click cannot be recovered. The bot saves each received vote and interaction ID together before publishing the new views. It never infers votes from a displayed tally. If the bot stops between posting and saving a new poll, remove that poll and start another. A missing stored poll ignores clicks.

The bot deletes its poll document when it receives a retraction or UI removal. If it misses that event, retained data can remain. Deleting the bot account removes access to all versions and schedules destruction of its encryption keys under the account-erasure policy. Retire any optional local database separately.

## Verify

```sh
mise x -- pnpm --filter @chatto/example-poll-bot check
mise x -- pnpm --filter @chatto/example-poll-bot test
mise x -- pnpm --filter chatto-frontend exec playwright test e2e/poll-bot.test.ts --workers=1
```
