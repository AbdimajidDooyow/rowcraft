# Studio design direction

## Current project workspace

Sign in with a private key, then select a workspace by owner. A role label explains access. Readers see project names and revisions. Editors and owners can create, rename or explicitly confirm permanent deletion. On a conflict, Load latest fetches the new revision and keeps the draft for review. Saving or deleting then requires a separate confirmation. Refresh workspaces updates grants and discards the active draft. Sign out requests server revocation.

### Dataset workspace

Open datasets keeps the project visible. The dataset navigator shows the latest version per source, while the explorer pins an explicit version. A narrow screen moves navigation above the table and keeps wide content inside a focusable scroll region. Column buttons expose direction via aria-sort. Null and empty badges use text. Row numbers identify source records even after filtering or sorting.

File selection and drop converge on the same two-step form. Inspection displays the first five records and full-file inferred types. A column can be kept as text. Changing dialect or null policy invalidates the sample. Byte progress is separate from server validation and publication. Stop transfer aborts the network request. If a response was lost, repeat confirmation without editing to reuse the key. Cancel discards the draft. Reopen the project to check the catalog after an uncertain save.

### Quality profile

Switch between Rows and Quality profile with named pressed buttons. The profile opens the latest job on the selected immutable version. Readers can refresh. Editors can run, retry a lost submission or cancel active work. An announced state and labeled progress bar distinguish queueing, retry, processing, cancellation and completion. Attempt history retains timestamps and safe outcomes. Switching views or versions discards stale responses.

The report labels coverage, ranks findings by affected count and includes a keyboard-scrollable statistics table. Select a column button for its length, majority type and numeric distribution when available. Counts, rule definitions and rounding labels remain visible without color cues.

### Cleaning a version

Transform opens a local draft tied to the selected version. Ranked fixes identify the rule, affected column or key, row count and a concrete change. Dismiss hides a suggestion for this draft. Accept starts an editable first step. Add further steps with the keyboard. The column choices follow earlier steps. The server reports an invalid step by number and disables execution until a current preview succeeds. Switching between Rows, Quality profile and Transform keeps the draft on that version. Switching versions or leaving the explorer discards it.

The sample and full run counts are labeled separately. A successful run offers its output version. Source details on that version show the producing job, parameters and a link to the pinned parent. Load run steps on the input to copy the latest request. An unedited replay compares the stored SHA-256 of schema and rows. Readers can inspect evidence and run details.

### Pipeline editor

Open Pipelines in a project with data. A new draft starts with one input and one output. Name the pipeline and input, pick a version and add a transform after the selected node. The list and canvas share selection. The inspector uses the previous operation's schema. Connect by dragging a handle or choosing Table input in the target inspector. Select Disconnected to free a port. Use Undo for up to 50 edits, or Arrange to lay out nodes in path order. A narrow display maps the same positions onto a vertical path.

The focusable summary reports connection and operation problems. Save validates the complete graph and appends an immutable revision. A concurrent edit leaves the draft visible for saving separately. Revision history reopens a saved definition. Changing a compatible binding leaves the revision intact. A mismatched schema disables running. Choose the matching version or adapt and save another revision. Leaving the project or refreshing the workspace discards local drafts.

Run history lists attempts and highlights the node being processed. Review failed node moves focus to its inspector. Correct the step, save and run again. A run refers to saved operations even when a draft is open. Source details on a published version link back to that run and revision. Readers can inspect and navigate.

Choose + Combine inputs to add a second named slot and a combination node. Use the two table-input selectors or the separate canvas ports to wire it. Both binding selectors show dataset name and exact version. The inspector uses labeled column pairs, join type and duplicate handling. Compare keeps the baseline on the left and announces the four totals with text labels. A derived version links to each parent, including a parent saved under another dataset in the project.

The remaining interaction model is proposed for future [product journeys](PRODUCT.md).

## Workspace

Keep the active project, dataset version or pipeline revision and unsaved state visible. Use compact navigation for datasets, pipelines and run history. Give the central workspace to the current task. A collapsible inspector can show column details, operation parameters or run diagnostics without losing selection.

Use a restrained neutral surface, one primary action color, readable system type, tabular figures for measurements and monospaced type for identifiers. Define tokens for spacing, contrast, focus, selection and semantic states before introducing themes. Evaluate Tailwind CSS for tokens and shadcn/ui for accessible primitives. Keep feature-specific behavior out of shared primitives.

## Views and behavior

- **Import.** Show a sample, detected encoding and dialect, editable types and a summary of rejected records. Separate confirmation from parsing. Canceling returns to the prior valid state.
- **Explore.** Keep column names, types and sort direction visible while scrolling. Distinguish empty strings, nulls, truncation and invalid cells with text or icons. Preserve focus and scroll position when fetching another page. Label a sample with its size and source version.
- **Quality.** Rank findings by affected count and severity. Show evidence, confidence when meaningful and expected impact. Preview a suggested step beside the original values. Allow dismissal without modifying a version.
- **Run.** Display pinned inputs, timestamps and node state. Use indeterminate progress when totals are unknown. Distinguish cancellation requested from canceled. Keep failed attempts inspectable. Offer a safe retry or a route back to an editable copy.
- **Compare and analyze.** Label left and right versions, key policy, filters and units. Pair ECharts visualizations with an accessible data summary and table. Bound chart points and explain aggregation. Make export scope explicit.

## State and accessibility checks

For each surface exercise first use, loading, empty result, partial data, stale response, denied access, error and recovery where applicable. Switching versions mid-request must never display the old rows under the new label. A conflicted save should preserve the local draft.

Target WCAG 2.2 AA. Test keyboard-only navigation, visible focus, screen reader names and announcements, reduced motion, contrast and 200% zoom. Use text with status colors. Restore focus after dialogs. On narrow screens collapse inspectors before hiding primary controls and contain wide tables within their own scroll region. Validate dense views with long labels, mixed direction text and large numeric values.
