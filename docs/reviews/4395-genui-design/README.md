# GenUI component composition review

Review for [#4395](https://github.com/chattocorp/chatto/issues/4395). Baseline: `b191c1cec2fdf7a1d6e79b6e5e434e0c77c45ab4`, fetched from `main`. This baseline includes the shared panel and field-spacing changes in [#4398](https://github.com/chattocorp/chatto/pull/4398).

## Answer

Standard form controls and sections provide a clear starting point without custom spacing. Release Bot needs changes to its example composition and replacement content. The review does not establish a need to change global colour or radius tokens. One separate finding concerns the direction of mixed-script submission notices in the GenUI renderer.

The existing gallery remains unchanged. The comparison study used local, untracked stories and existing primitives. It is evidence for a recommendation, not an approved implementation.

## Findings, ranked by impact

| Rank | Impact | Finding                                                                                                                                                    | Owner          | Smallest useful change                                                                                                                                                         |
| ---- | ------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1    | Medium | The latest release result loses its identity. Rollout omits the service; completion omits both service and version.                                        | Bot example    | Keep compact service/version metadata in replacement views. [Prepared follow-up](follow-ups/retain-release-context.md).                                                        |
| 2    | Medium | Completed progress competes with the approval decision. The full blue bar is 8 px above two filled actions; the actions wrap into separate rows at 390 px. | Bot example    | Use a section, compact completed status and a clear action hierarchy. Keep live progress while rollout runs. [Prepared follow-up](follow-ups/balance-release-composition.md).  |
| 3    | Low    | An Arabic action label makes an English recipient sentence resolve to RTL. Publisher content determines the enclosing sentence direction.                  | GenUI renderer | Use locale direction and isolate interpolated action/author names. Preserve plain text and accessible descriptions. [Prepared follow-up](follow-ups/isolate-notice-labels.md). |

These are design-review priorities, not security severity ratings. No global shared-system defect was established by the sampled comparisons.

The authenticated account has read access to the upstream repository. GitHub rejected upstream `CreateIssue` and `CreatePullRequest` requests. The linked follow-up descriptions are ready for upstream maintainers; no fork issues were opened.

## Evidence

### Approval hierarchy

The heading, environment badges, service/version list and description communicate the proposed change. “Production” includes a warning icon. “Block release” and “Approve release” describe different operations in words, so colour is not their only distinction. However, their filled emphasis competes with an already-complete progress bar.

![Approval at desktop/light and phone/dark widths, with numbered notes](evidence/01-release-approval.jpg)

### Replacement context

Readers see the latest view in full, not a history of the controls. The completed view says “Release complete” and “All instances healthy” but does not identify the service or version. Keep this context in the result itself.

![Approval, rollout and completion compared](evidence/02-release-context.jpg)

### Errors, long labels and RTL

Poll Bot's explicit field error has visible text, an invalid border, and an accessible description. Submitting empty required fields focused the Question control and displayed “Required” errors. The ten-option example retained its complete action label: the button grew from 32 to 50 px. No page-wide horizontal overflow was measured in the recorded observations.

RTL fields, numbered prefixes and action alignment worked in the sampled states. The English recipient notice is a narrower exception: `dir="auto"` selects RTL from the interpolated Arabic action label. This review used English UI messages with Arabic content; it is not a complete Arabic translation audit.

![Poll Bot field errors, long labels and RTL notice](evidence/03-poll-stress.jpg)

### Ordinary Chatto comparison

The Profile story renders the real settings page with local fixtures. Editing the display name enabled Save/Discard; no settings were submitted. Its inputs and GenUI inputs both measured 40 px high with 12 px corners. Profile's default actions are 40 px high. GenUI explicitly requests small actions with a 32 px minimum.

The outer message frame, pills and labelled buttons use existing 8 / 4 / 12 px radius recipes. Different roles use different geometry. This comparison does not justify changing all radii. Shared `ProgressBar` also uses the button-action fill token; the ordinary desktop-update component displays it while downloading and changes to status/actions when ready. The token is an established convention, not by itself a defect.

![Ordinary Profile settings compared with a GenUI form](evidence/04-shared-controls.jpg)

## Existing-primitives comparison

The local study replaced the approval stack with a section, keeping the same heading, badges, metadata, description and test count. The section supplies its default 16 px gap. A success badge and `128 / 128` replace the completed bar. The existing default button makes Block quieter. That treatment fits this example because blocking keeps the current version; a genuinely destructive operation still needs appropriate emphasis and explicit consequences.

![Baseline and local study using existing primitives](evidence/05-existing-primitives.jpg)

The study also retained service/version metadata after updates and used a compact finished result. Determinate instance progress and indeterminate error-rate activity remained during rollout. No custom gap values, new primitive, schema extension or shared token change was needed.

![Baseline completion and a result that retains service/version context](evidence/06-completion-study.jpg)

## What works across the gallery

- Heading, body, metadata and badge typography distinguish their roles. Status labels remain explicit in both themes.
- Key-value lists provide a stable label/value relationship. Rows and actions wrap instead of forcing page-wide horizontal scrolling.
- Shared fields retain labels, descriptions, errors and required indicators. Mixed-requirement field groups retain individual labels; repeated alternatives use numbered prefixes.
- Calendar Bot groups availability and times with a section. Help Desk and Kitchen Bot show coherent form groups and a distinct submission notice. The quiz keeps its question and choices together. Task Bot uses a divider to separate progress from remaining work.
- Buttons retain readable labels when wrapping. Disabled and pending examples retain their controls. Numeric progress includes a label and value; unknown progress does not invent a percentage.
- The renderer's compact stack default is 8 px; sections and forms default to 16 px. These existing choices explain the Release Bot density difference. They do not require a global spacing change.

## Scope and verification

| Surface          | Coverage                                                                                                                                                                       |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| GenUI Components | All 17 stories at 1280 × 900 and 390 × 844, light and dark                                                                                                                     |
| Bot scenarios    | All six initial scenarios at both widths/themes; Release Bot approval → rollout → completion; blocked state sampled                                                            |
| Poll Bot         | Creation, narrow, error, ten options/long labels, RTL, pending, voting and results at both widths/themes; required-field validation and mixed-script notice checked separately |
| Ordinary Chatto  | Real Profile settings component in its Storybook screen, both widths/themes                                                                                                    |
| Local study      | Approval → rollout → completion at both widths/themes                                                                                                                          |

The [capture matrix](matrix.csv) records 150 DOM/layout observations with zero page-wide horizontal-overflow measurements. Screenshots and contact sheets were inspected for the relevant comparisons. These observations are not 150 unit-test passes and do not establish complete accessibility conformance.

Final evidence used capture-only reduced-motion CSS to avoid entrance/theme transition frames. Product styles and stories were not edited. This review did not test live bot delivery, a connected production server, other browser engines, or every locale. Those are outside this standalone composition review.

Checks:

- `pnpm --dir apps/frontend exec svelte-kit sync`: passed.
- `npx --yes @sveltejs/mcp svelte-autofixer apps/frontend/.context/ReleaseStudy.stories.svelte`: no issues or suggestions.
- `pnpm exec prettier --check docs/reviews/4395-genui-design/README.md`: passed.
- `git diff --check`: passed.
- No full-repository build, typecheck, lint, unit-test, Go-test or vet suite was run. This review changes documentation and evidence only, and the requester limited local CPU usage.

The implementation issues should add focused regression coverage when they change behaviour. This review adds no product behaviour to unit-test. The review is ready for a draft PR and requires human assessment of the findings and study before implementation.
