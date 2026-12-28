---
type: feature
---

Bots can now keep small JSON documents on their server and recover them after a restart. Operators must grant `storage.use` to the bot within its owner's authority. Separate limits bound live data, request rates and retained history. The example Poll Bot uses server storage by default; an explicit `POLL_BOT_DB` keeps its disk-backed mode.
