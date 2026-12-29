Follow-up from #4395. Owner: **GenUI renderer / form notice**. Review priority: low.

Open Storybook → GenUI → Poll Bot → Right to left at 390 px, with English UI messages. The notice is `“إنشاء استطلاع” sends your answers to Poll Bot.` Its computed direction is RTL because `GenUIForm.svelte` wraps a plain interpolated translation in `dir="auto"`. The first strong text comes from the Arabic action label, so publisher content chooses the direction of the enclosing English sentence. This also occurs with the global direction set to LTR.

Keep the notice's direction tied to the UI locale and isolate interpolated action/author names. Preserve plain-text rendering, the complete translated sentence, and the button's `aria-describedby` association. This is not a request to change field or action alignment: those worked in the sampled RTL layouts.

Acceptance:

- Test English UI text with Arabic action labels and Latin/Arabic author names.
- Test the reverse-direction context with opposite-direction labels/names.
- Quotes, punctuation and wrapping preserve the sentence's reading order at phone and desktop widths, in both themes.
- Keep submission notices separate from ordinary actions and add a focused regression test.

[Annotated RTL evidence, panel 3](https://github.com/Himanshu-0FFicial/chatto/blob/review/issue-4395-genui-design/docs/reviews/4395-genui-design/evidence/03-poll-stress.jpg).
