Follow-up from #4395. Owner: **bot example**. Review priority: medium.

In Storybook → GenUI → Bot scenarios → Review a release, the completed 128 / 128 test bar uses the approval button's blue and sits 8 px above two filled alternatives. At 390 px, the actions wrap into separate rows. Both labels remain readable, but completed status competes with the approval decision.

A separate local study used the existing `section` (default 16 px gaps), a success badge plus count for completed tests, and the existing default button for Block release. It improved grouping without custom gap values, new primitives or schema changes. In this example, Block preserves the current version; confirm that consequence before choosing its emphasis. Keep genuine destructive actions explicitly labelled and appropriately styled.

Acceptance:

- Make the recommended action visually primary in desktop/phone, light/dark, including wrapped actions.
- Prefer compact finished results; retain determinate/indeterminate progress during rollout.
- Use existing primitives first. Preserve the current gallery baseline for comparison during implementation review.
- Add focused story/component coverage for the selected composition.

[Baseline](https://github.com/Himanshu-0FFicial/chatto/blob/review/issue-4395-genui-design/docs/reviews/4395-genui-design/evidence/01-release-approval.jpg), [existing-primitives study](https://github.com/Himanshu-0FFicial/chatto/blob/review/issue-4395-genui-design/docs/reviews/4395-genui-design/evidence/05-existing-primitives.jpg).
