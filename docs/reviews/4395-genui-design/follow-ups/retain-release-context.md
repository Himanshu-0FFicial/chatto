Follow-up from #4395. Owner: **bot example**. Review priority: medium.

At baseline `b191c1cec`, open Storybook → GenUI → Bot scenarios → Review a release. Select **Approve release**, then **Refresh status**. The initial request names `checkout-api` and `v2.8.3 → v2.8.4`. Rollout drops the service, and completion drops both service and version. Each response replaces the whole view, so the latest result cannot identify the release by itself.

Keep a compact service/version summary in rollout, completion and blocked states using the existing key-value list or text primitives. Do not change shared tokens or the renderer for this content issue.

Acceptance:

- Service and relevant version remain visible in each replacement state.
- Check 1280 px and 390 px widths in light/dark themes.
- Add focused coverage for the replacement documents and keep a representative story.

[Annotated baseline evidence](https://github.com/Himanshu-0FFicial/chatto/blob/review/issue-4395-genui-design/docs/reviews/4395-genui-design/evidence/02-release-context.jpg).
