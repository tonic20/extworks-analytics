# Product analytics

Extworks measures a task from its first event to a goal. Define the question and the start and success events before connecting a product. See [project setup](sdk.md) and [the backend guide](backend.md).

## When an attempt starts

Start each user-initiated attempt in the handler for the action that requests the task. Record it before asking for permission, opening a connection or waiting for a response. A click, a keyboard shortcut and a menu command that request the same task should use the same handler. Dispatch analytics without delaying the task.

For example, an export funnel can track these steps.

| Event | When to record it |
|---|---|
| `export_requested` | The user activates Export |
| `export_started` | The worker confirms it started processing |
| `export_completed` | The application confirms the file was saved |

Keep the same flow ID through those steps. If the user cancels a permission prompt, record a stop on that attempt. If the worker fails to start, record an error. Both attempts belong in the denominator even though neither reached the second step.

Give each explicit retry a new flow. Automatic retries and reconnects continue the existing attempt. Record intermediate milestones once per attempt and count success only on confirmation. Verify that opening the screen alone creates no attempt.

## Reports

| View | Question |
|---|---|
| Overview | How many attempts started and how many reached the goal? |
| Events | Which features appear, how often and in what share of eligible attempts? |
| Funnels | Which ordered step loses the most attempts? |
| Retention | How many profiles reach a goal again and how frequently? |
| Versions | How do goal and error rates vary by extension release? |
| Journeys | Which events and approved properties preceded a particular outcome? |

Filters apply to the selected project. Ranges include the current UTC day by default. Select **Today** to isolate it. Visible live reports check for changes every five seconds. Choose **Use complete days** to end a multi-day range on yesterday and enable comparisons when a baseline exists. A flow starts on its first start event. By default it has 30 minutes to complete. Event sequence resolves delivery order. The first terminal outcome wins. Feature events within the window still count after success. An explicit stop is short, an unfinished attempt is pending until timeout and then unknown. Repeated events increase counts but reach counts each eligible attempt once.

### All-time funnels

For a one-time outcome such as completing onboarding, enable **All-time funnel** on a website-only project with browser retention off. The overview shows all starts, goals and conversion since collection began. A start stays pending until an outcome arrives. Scheduled event cleanup preserves these flows, so use this setting only for projects that can keep their events indefinitely. Disabling it restores the usual timeout and cleanup rules.

### Report labels and error categories

Open **Manage projects** and select a project. Under **Event display names**, give registered events readable names. Event keys stay the same in filters, stored events and the SDK configuration.

Under **Error names and categories**, enter a display name and category for each allowed value of the error event. For example, assign `full` and `quota` to **Storage** and `locked` to **Access**. Errors with no property use `other`. Each project has its own names and categories. Save to apply changes to past and future reports.

For a 30-minute window, goal and error rates exclude pending attempts. For all-time funnels, both rates use all starts, including pending attempts. Short and unknown attempts stay in the denominator. Each category uses that same denominator. Expand a category and select a reason to inspect the matching journeys. Unassigned and historical reasons appear under **Uncategorized**. Leave every category blank to hide this breakdown. A blank name uses the event or reason key with spaces in place of underscores.

### Feature usage

On **Events**, use **Add event** or check rows to compare daily counts on one chart. Click an event name to show it alone. The URL preserves the selection. Each legend total covers the selected period.

Attempt events use the UTC day the attempt started. Event-only counts use the UTC day each event occurred. A shared event name produces two distinct series. Event-only data has no attempts, reach, journeys or retention. Clear channel and source filters to include these events. Browser and version filters apply to both kinds. Expand **Sources** for the most frequent browser and version combinations. The 100-group display limit applies only to the breakdown.

By default, Overview shows all additional events recorded in the filtered attempts. It excludes funnel steps, the error event and the stop event. Each row shows the number and percentage of eligible attempts that included the event at least once.

To customize the card, open **Manage projects**, select the project and enable **Choose events manually** under **Feature usage**. Select any registered events, including funnel steps, and save the settings. New events stay off the card until you select them. Use **Clear all** and save to hide the card, or turn off manual selection to restore the default. These settings affect only Overview. Collection and the Events report stay unchanged.

## Identity and activity

A random UUID identifies a browser profile or extension installation within one project. It is pseudonymous. Clearing storage or resetting the ID starts a new history. Different devices remain separate. Do not send names, internal account identifiers, URLs, text, files or other user content.

The separate [account activity report](backend.md#account-activity-and-mcp-calls) counts members across devices and MCP using a dedicated random UUID supplied by a trusted backend. It retains daily membership for 90 UTC days. Public clients cannot send these markers.

On the Retention page, DAU, WAU and MAU count distinct browser or installation IDs that reached a goal over 1, 7 and 30 UTC days ending on the last selected date, including activity so far on a partial day. Changing the chart range changes the number of plotted dates. Frequency shows the distribution of successful days over the last 30 days. Unlinked attempts contribute to ordinary reports only. Event-only clients supply neither flows nor installation IDs.

Cohorts use the first observed goal, grouped into seven-day rows. D1, D3, D7, D14 and D30 measure another goal exactly that many UTC dates later. The denominator includes only IDs whose return day has ended in UTC. Cohort filters select the first goal and a later release can still count as a return. Active counts filter each successful day. A profile can have many attempts on a day and count once.

## Architecture and storage

One Go process serves the Echo collector, authenticated reports, a Vue dashboard, public pages and a River worker. PostgreSQL stores project definitions, event rows, flow dimensions and daily activity. Public and private hosts are isolated. The database starts empty. Synthetic examples are confined to tests and the offline demo.

The worker rebuilds recent history hourly. Reports merge fresh attempts with prior daily records without double counting. Activity expires after 119 days and a profile returning after that gap can enter a new cohort. Raw event pruning is configurable. See [maintenance](backend.md#maintenance) and [operational checks](production.md) before rollout.
