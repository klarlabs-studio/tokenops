# ADR 0023 — Friction: the mistakes agents repeat, from a closed list

- **Status:** Proposed
- **Date:** 2026-12-25
- **Deciders:** TokenOps maintainers
- **Related:** issue #1115, ADR 0005 (the promotion bar), ADR 0010 (the
  daemon API serves every surface), ADR 0012 (team plane), ADR 0019
  (derived figures follow changes), ADR 0022 (judged on the developer's
  own weeks), klarlabs-studio/roady#164

## Context

Agents repeat the same small mistakes across sessions. The work still
gets done, so nobody notices, and no single session looks unusual.
TokenOps reads every transcript in the background and could count them.

Measured on the maintainer's Claude Code transcripts, with each call
counted once:

- **Most of these failures are not marked as failures.** An unquoted
  `--include=*.go` makes zsh drop the command, and a pipe or `;` after it
  hides the exit status. Of 941 such failures, 41 were marked as errors.
  The other 900 looked like success, and an agent can read the missing
  output as "no matches".
- **The rate moves without any fix.** That mistake fell from 17.1 to 7.3
  per 1,000 Bash calls in four weeks while its count rose from 100 to 236.
  Comparing neighbouring weeks with no known fix, "down 30%" would have
  claimed success in 8 of 16 comparisons; the rule in decision 6 did in
  one.

## Decision

1. **A closed list of classes.** Each failed tool call gets one class
   (`internal/contexts/coaching/friction`). A failure no rule recognises
   is unknown and is never guessed.
   - *Can become a finding:* an unquoted pattern in an option, a command
     denied by a permission rule, a GNU program macOS does not have, a
     blocked foreground wait, an edit of a file not read since it changed,
     arguments that do not fit a tool's schema, a command in a variable
     that zsh does not split.
   - *Only counted:* other shell errors, a path pattern without a match,
     a missing path or program, an edit whose text was not found, tool
     timeouts, worktree isolation, denials by the harness's safety check,
     doubtful cases, unknown.
   - *Not friction:* any other non-zero exit (a red test, an empty
     search), and calls the operator rejected or the harness cut off.
2. **Shell errors are read in successful Bash output too, and must be the
   shell's own.** The line must start with the prefix of the shell Claude
   Code runs commands in, `(eval):<line>:`, and name a line the command
   has. For a class that can become a finding, the command must also have
   run the word the error names: outside quotes, comments and heredocs, or,
   for an unsplit variable, assigned to one. Otherwise the output may be
   quoting a log, a transcript or a fixture, and the case is counted as
   doubtful, apart from the rest.
3. **Threshold.** Within 14 days: at least 5 failures outside the busiest
   session, in at least 3 sessions and on at least 3 days. One friction
   finding shows at a time, at level info, the largest first; one that is
   answered or hidden gives its place to the next. ADR 0005's
   bar decides which classes may show at all.
4. **A fixed scope per class.** Denials by a rule are per repository,
   because rules are. The other classes are habits of the agent, the shell
   and the machine: one finding for the machine, with the counts per
   repository in it. The key is `friction:<class>`, with the repository
   added for a denial, and holds no figure.
5. **One suggested fix per class, from a fixed list.** TokenOps writes it
   nowhere by itself. The fix for a denial names the allowed way ("tell
   the agent what to use instead") and never suggests loosening a rule. A
   denial by the harness's safety check is never a finding.
6. **"Did it help" is measured from the day the operator says it was
   fixed,** a new answer (`tokenops coach tip fixed`) beside acknowledged,
   expected and snoozed. Only the operator gives it: an agent reading the
   finding is told the fix, not the answers. It compares failures per
   1,000 calls of the tool in the 14 days before that day with those
   after it:
   - *too early:* 14 whole days have not passed, or fewer than 10
     failures would have been expected at the old rate. The days after are
     then read on until 10 would have been;
   - *fell:* the 95% upper bound of the rate ratio, resampled by session,
     is under 0.5;
   - *not fallen:* enough data and no such fall. The finding comes back
     and says so;
   - *not measured:* no failure was counted before, the class's detection
     changed between the two periods, or the class stopped appearing while
     unknown failures rose, which is what a reworded message looks like.
     Each class's rules carry a revision, stored with its counts, so
     counts made by different rules are never compared.

   The verdict is reached once, on the first day with enough to go on: a
   test repeated daily would find a fall by chance sooner or later. A fall
   is not proof of its cause. The result names a change of the main model
   between the periods. The client's version is not recorded, so a change
   of it is not named.
7. **No second reader.** The transcript reader sets the class on the
   record it already makes, and the daemon's session analysis counts them.
   A call is counted once, by its id: a resumed session repeats the calls
   before it. Counts are kept per day, because Claude Code deletes old
   transcripts.
8. **Everything stays on this machine.** Commands, output and paths do not
   leave the classifier: its answer is a number. The command of a call
   still running is held in memory until its result is read, and is never
   saved; a result read after a restart, without it, is doubtful. The day rows and the
   repository names are read by the local surfaces only, and are in
   neither the team upload nor the OpenTelemetry export. Tests hold both.
   The answers are kept in a file of their own, not in the coach's
   ledger.
9. **What an agent reads is not local.** It goes to the agent's model
   provider. The MCP server, and the CLI when an agent or its hook runs it
   (a prompt hook prints the glance into the agent's context), say how
   many repositories a finding concerns and not which. A denial's own
   repository is named only to an agent working in it; to any other it is
   "one repository". The menu bar, the local API and a person's terminal
   show the names.
10. **Claude Code first.** Other clients read "not covered", not "none".
   So does a shell that does not write zsh's `(eval)` prefix: its harness
   errors are read, its shell errors are not.

## Consequences

- TokenOps can name a mistake no exit status shows.
- The rules depend on the wording of Claude Code and zsh. A rewording
  makes a class go quiet, which reads as "not measured", not as success.
- Some real mistakes land in doubtful, such as a pattern built from a
  variable. An undercount is preferred to a false finding.
- Rare classes may read "too early" for a long time.

## Execution notes

- **2026-12-25, 70 real cases judged by one agent.** It read each
  case itself; nobody checked its verdicts. Drawn at random within
  each class from the maintainer's sessions: 12 to 25 December, and 30
  days for the two rare classes. "Useful" means the class's fix would
  have prevented the failure.

  | Class | Judged | Class right | Useful | Unclear |
  |---|---|---|---|---|
  | unquoted_option_pattern | 10 | 10 | 10 | 0 |
  | denied_by_rule | 12 | 12 | 10 | 2 |
  | missing_gnu_tool | 8 | 8 | 8 | 0 |
  | blocked_wait | 8 | 8 | 8 | 0 |
  | edit_before_read | 8 | 8 | 5 | 3 |
  | invalid_tool_arguments | 8 | 8 | 8 | 0 |
  | unsplit_variable | 3 | 3 | 3 | 0 |

  Of the 13 doubtful cases (all there were), 10 were quoted logs and 3
  were real errors, 2 of them unquoted patterns inside `"$(…)"`. No
  quoted text was found among the 57 cases counted as failures.

  Four classes show from the start: unquoted_option_pattern,
  denied_by_rule, missing_gnu_tool and blocked_wait, with 38 judged, 36
  useful and 2 unclear. The other three stay off: edit_before_read is too
  often unclear, invalid_tool_arguments is mostly a matter of single
  tools, and unsplit_variable is below the threshold. ADR 0005's bar also
  asks that a finding is acted on, which only use can show; a class that
  is not is switched off again (`promoted` in `fixes.go`).
