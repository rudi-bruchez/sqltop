# Changelog

Versioning follows `docs/SPECS.md` section 11: zero-major while the shape can
still change, and the tag is cut when the milestone works rather than when the
constant changes.

## 0.7.1, 31 December 2026

This release makes a session capture say what it holds. A capture could lose
its last statements, keep one that belonged to somebody else, or leave a short
file behind without a word. Traces written by an earlier version may have any
of these, and nothing in them shows it.

- A capture keeps the statements that ran just before it ended. Stopping used
  to drop the event session without a last read, which lost up to two seconds
  of work, and always the last statements of a session that disconnected.
- A capture no longer records a statement before checking whose session it
  read. A failed check used to let one through, and a session handed over by
  the pool at that moment put its next owner's statement in the file.
- A trace file that could not be written whole says so, in the panel, instead
  of leaving a short file behind a count that kept rising.
- The capture panel counts what was captured, not the 500 rows it keeps.
- The history of a session keeps databases apart. The same text run in two
  databases was one row, under the first name and with the highest cost.
- sqltop exits with the error when its web server fails, instead of staying up
  with nothing listening.

## 0.7.0, 8 October 2026

This release adds the queries view, specified since the start and never built:
what the server has been seen running over the retention window, folded by
statement shape and by database. It also narrows what sqltop leaves readable
on disk, since those files carry production SQL with its literals:
`snapshots/`, `plans/` and `traces/` are created for their owner alone, and an
existing `.env` loses the world's access when the tool writes to it.

- A queries view, on `q`: what the whole server has been seen running over the
  retention window, folded by statement shape and by database, the expensive
  first. It is the view of `docs/SPECS.md` section 7 that had been specified
  since the start and never built, and it sends nothing to the monitored
  server, since every sample it reads was already collected for the grid.
  It counts runs rather than executions, a run being a streak of consecutive
  ticks on one session, because a window that samples cannot count what began
  and ended between two ticks. Section 7.1 records what that does and does not
  mean.
- Switching tabs no longer relies on a hard-coded list of panels, which left a
  newly added view fetching its rows, drawing them, and staying hidden.
- The files this tool writes beside the binary, under `snapshots/`, `plans/`
  and `traces/`, are created for their owner alone. They carry the SQL text of
  production statements with their literals, next to the logins and hosts that
  ran them, and the default mode handed all of that to every account on the
  machine. That matters most on the shared administration host this tool is
  meant to be copied to.
- Writing to a `.env` that already exists now takes the world's access away,
  leaving a group grant alone. A file created at 0600 was never the problem;
  the problem was the file the README told the reader to create, since a shell
  redirection leaves it readable by everybody, and the connect page's save
  wrote a freshly typed password straight back into it. The README now says to
  narrow it, and says why.
- `Redacted` refuses what it cannot redact instead of handing it back whole. It
  only ever replaced a password carried in a URL's userinfo, and `url.Parse`
  accepts an ADO connection string as a relative path without complaining, so
  `server=db01;password=secret` came back unchanged and unmarked. Its test
  covered the format that worked and the format that fails to parse, never the
  one it got wrong.

## 0.6.0, 12 September 2026

- Started without a connection string, sqltop no longer exits with one log
  line. It serves a connect page on the address it prints, with the same
  token, and builds the string from what a DBA types the way SSMS takes it:
  `db01`, `db01\SALES`, `db01,14330`. On success the monitor takes the same
  socket over, so the tab that was already open becomes the interface. The
  result can be saved to `.env`, and the box is offered only when the next run
  would actually read it.
- Kerberos is deliberately not on that page. The pure Go library under the
  driver cannot parse the stock Fedora and RHEL `krb5.conf`, ignores its
  `includedir`, and reads a credential cache only from a file, where those
  distributions default to `KEYRING:` or `KCM:`. `docs/SPECS.md` section 3.3
  now says what a hand-written Kerberos string needs instead, and records that
  Microsoft Entra was never linked into the binary.
- The sessions view no longer fails while connections are being opened.
  `sys.dm_exec_sessions` carries 1900-01-01 in `login_time` and
  `last_request_end_time` for a session still logging in, and a hundred and
  twenty-six years overflows `DATEDIFF` even in seconds, so one such row
  failed the whole list. On a server whose pools open connections all the
  time, that was most reads.
- A list view no longer carries the marker of a history panel holding the
  grid. The hold belongs to the grid, but the marker stayed on the
  transactions and log views while they went on refreshing every five
  seconds, and `y` could not clear it there, which read as those views not
  refreshing at all.
- The list views now say how many rows they read and when. A log list looks
  the same from one read to the next, and nothing else on screen showed the
  read happening.
- The selected row is visible at a glance, a clear band with an accent bar,
  where it used to sit one shade from the hover colour. The panels under the
  grid all describe that row.

- The default sampling cadence moves from one second to five, on the request
  tier and the counter tier together. The two move together because `f` and
  `/api/period` drive the request tier alone, and leaving the counters at a
  second would put the dashboard five ticks ahead of the grid it sits above.
  `f` still steps through 1, 2, 5, 10 and 30 seconds.
- `p` now holds the display at the moment it is pressed. The panels backed by
  a request, the plan, the history and the session waits, checked the pause
  only when deciding whether to ask again, so a response already in flight
  landed afterwards and repainted a panel that was supposed to be frozen. The
  same defect was in the sessions, transactions and log views.
- An open history panel holds the display on its own, without `p`, and lets it
  go when the panel is closed. A pause taken with `p` beforehand survives that
  close. A held display carries the same marker as a paused one.
- Walking the selection with the plan panel open called a function that was
  never defined and threw on every keypress. The panel caught up on the next
  tick, which is why nothing looked wrong. All three request-backed panels now
  follow the selection, not just the plan.

## 0.5.0, 31 August 2026

The scoped statement capture, and with it the one thing this tool creates on a
server it is watching.

- `c` captures every batch and RPC completed on the selected session, through
  an Extended Events session created for it and destroyed when the capture
  ends. Statements reach a JSON Lines file under `traces/` beside the binary as
  they arrive, so a process killed mid-capture still leaves a readable trace
  whose last record says it was not a clean end. The panel is a grid like any
  other and its columns configure the same way.
- Nothing about it runs without `-capture` on the command line. Without that
  flag the tool creates and drops nothing at all, the recovery sweep included,
  and the panel says which flag is missing rather than going quiet.
- The capture ends on the key, on the ten minute cap, when the session ends,
  when the connection pool hands that session to somebody else, when the
  browser has been gone for thirty seconds, when the server has been
  unreachable for a minute, and on shutdown. The panel always says which.
- What was lost is counted rather than hidden. The ring buffer holds whichever
  of a thousand events and 1024 KB comes first, so drained every two seconds
  the capture keeps up with about five hundred statements a second and reports
  exactly how many it missed past that.
- An event session outlives the process that made it, so a sweep removes what a
  crash left behind. It never touches a running capture younger than twice the
  cap, because several people can watch one server and destroying a colleague's
  capture is the worse failure. That also means a crashed capture is not
  cleaned promptly: it runs until it passes the threshold.
- Known limits, all stated in `docs/specs/2026-08-30-session-capture-design.md`:
  Azure SQL Database is refused, a failover is neither detected nor recovered
  from, and the cost of event dispatch falls on the watched workload's threads
  where this tool's own observation budget cannot see it.
- `docs/SPECS.md` section 7 gave up `c`, which it had reserved for a sub-mode of
  the unwritten Waits view. That view will use `g`.

- `y` shows what the selected session has been seen running over the
  retention window: one row per statement, when it was last seen, how long
  for, how many samples, its peaks, and the wait it was most often on. It is
  the first thing in the tool that reads the window back, and it costs the
  monitored server nothing.
- `n` shows what the selected session has waited on, from
  `sys.dm_exec_session_wait_stats`. SQL Server 2016 and later plus Azure;
  below that the panel says why it is empty.
- Fixed: the sessions view read `login_time` as the connection's age. A
  pooled connection handed back and taken out again is reset, and that reset
  moves `login_time` to now while `connect_time` stays. On any pooled
  application the `connected` column reported the age of the current
  checkout. There are now two columns, and the counters beside them are
  documented as per checkout, because the same reset zeroes them too.

## 0.4.0, 30 August 2026

The detail panel of section 9, and the first release meant to be read by
somebody who did not write it.

- `t` shows the selected row's statement under the grid, on the requests and
  blocking views: multiline as the server sent it, syntax highlighted by a
  tokeniser in the page rather than a library, and costing no request since
  the text is already in the browser.
- Fixed: `hidden` did not hide. A class that sets `display` beats the user
  agent's `[hidden]` rule on specificity, so the clear cross was drawn on
  every empty filter box and a server information row with no value was
  drawn empty rather than left out. Every test that asked the property
  agreed with the code and disagreed with the screen.
- The up and down arrows move the selection a row at a time through the
  grid, scrolling to follow it into rows the virtualised table has not drawn.
- The browser test now measures geometry on every view rather than on the
  one that was reported: headings and cells on one line, a row one line tall,
  the narrow columns coming out narrow, and the window's surplus landing on
  one column. It finds the reported defect on three views, not one.
- `e` follows the selected request through its plan as it runs, one line per
  operator, rows so far against the optimiser's estimate. It needs the
  lightweight profiling that is on by default from SQL Server 2019 and on
  Azure; below that it says so in one line and does nothing else.
- `d` writes the selected request's plan to `plans/` beside the binary as a
  `.sqlplan` file: the live plan with its row counts where the server keeps
  them, and the plan as compiled otherwise, with the name saying which.
- The sparklines are gone from the dashboard tiles. A hundred pixels of line
  over a rolling window is too little to read a slope from and too much to
  ignore; the honest version is a chart in a view of its own, with an axis,
  and that is not built.
- MIT licence, and the two captured research conversations unrelated to the
  tool are out of `docs/`.
- The throughput view of section 7 moves from `t` to `v`.

## 0.3.0, 30 August 2026

Four more views, the columns made configurable everywhere, the single-key
commands, and a query hint removed after it turned out to be most of what
this tool cost the server it watches.

- Every grid column of every view is listed in `sqltop.yaml` with an explicit
  switch and a place in the order, and `sqltop --write-config` writes all
  seventy-eight of them. A column can be moved by dragging its heading and
  shown or hidden from a panel off the status bar, and the layout is saved
  back to the file rather than to browser storage.
- Four single-key commands. `s` saves the visible state to
  `snapshots/server-yyyy-mm-dd-hhmmss.html` beside the binary, with the whole
  grid written out rather than the forty rows the virtualised table happens
  to hold. `p` pauses the display. `f` steps the sampling period through 1,
  2, 5, 10 and 30 seconds. `h` lists them.
- Four new views: blocking chains, open user sessions with how long each has
  held a transaction, open transactions with the objects they have locked,
  and every database's transaction log with its active portion and what is
  stopping it being reused. The blocking view needs no query; the other three
  run only while their tab is open.
- `OPTION (RECOMPILE)` removed from every query. It was measured at 7.6 ms of
  server CPU per call on the grid against 0.4 ms without it, and 12.6 ms per
  second against 1.8 ms across the three tier queries together, all of it
  compilation. Against a live instance under load the tool went from 32 to 53
  ms per second, throttling itself, to a steady 3.3.
- The connection names itself. `Application Name` is `sqltop` and the
  version, so `program_name` says which tool and which build produced the
  load. An explicit name in the DSN wins.
- Fixed, found by external review: two endpoints copied the configuration by
  assignment and so shared its maps, one to mutate and one to validate, which
  a pair of ordinary clients could turn into a fatal concurrent map access.
- Fixed: the configuration file was written in place, so a write that failed
  halfway left a truncated file rather than the one the user had. It is now
  written beside and renamed over.
- Fixed: the transactions view named a transaction after the lowest database
  id and counted every database it had touched, so a single insert into a
  single table reported three databases and named `master`.
- Fixed: the sessions view reported a session that was executing a statement
  at that instant as having been idle for several seconds, and showed
  physical reads under a heading saying logical reads.
- Fixed: pausing while a session, transaction or log view was open left it
  frozen after resuming.
- Fixed: the status, database and command columns of the grid drew nothing,
  and the items in the status bar ran into each other.

Still to come: the waits, repetitive-query, throughput and programs views,
the plan panel, the kill flow, and the instance switcher.

## 0.2.1, 30 August 2026

Sorting and filtering, and the verification that was missing under the 0.2
interface.

- Column sorting and per-column filtering in the request grid, placed in the
  browser after measuring every client-side candidate against a server-side
  twin. Five operators, read from what is typed rather than picked from a
  dropdown. Changing a filter re-anchors the view on the selected row.
- The configuration file is now `sqltop.yaml`. JSON is a subset of YAML, so
  an existing file works once renamed, and the resolution looks for both.
- An end-to-end test that drives the real page in a real browser from
  `go test`, hermetic and skipped when chromium or deno is missing. It closes
  the gap that mattered: two of thirty-three JavaScript functions had been
  reachable from any test, under a release that was mostly interface.
- A Firefox pass on the rendering bench, and a standing caveat with it: every
  figure in this project depends on what else the machine was running, which
  caught us three times in one day.
- Each dashboard group folds on its own. The full product version and the
  deployment kind sit beside the edition, and a filter box carries a cross to
  clear it.
- The counters query stopped trimming the columns it filters on, which was a
  per-row cost over fifteen hundred rows buying nothing: 4.38 ms per call to
  2.23.
- `sqlstress` no longer borrows sqltop's configuration type, which had broken
  it silently, and it has tests now.

## 0.2.0, 30 August 2026

The server dashboard, and a body of performance work on both sides of the
wire. The other views, the plan panel and the kill flow are still to come.

- The dashboard of `docs/SPECS.md` section 6, above the grid: instance, host,
  edition, version and uptime read once at connection, then thirty figures in
  four groups, each with a sparkline. An unavailable figure reads n/a and
  never falls back to the last value it had.
- Three families of figures the spec named and nothing collected: scheduler
  load, the memory clerks behind the buffer pool, plan cache and query
  memory, and tempdb broken into user objects, internal objects and version
  store. Plus the instance start time, which had been declared on the model
  and never once assigned.
- `docs/QUERIES.md`, every query the tool sends, extracted from the code by a
  test rather than copied, so it cannot drift. The catalogue behind it also
  walks the call sites, checks that each query carries its hints, and checks
  that none of them writes to the monitored server.
- Grid rows travel as positional arrays with the column order sent once per
  connection, which took a snapshot at 800 rows from 239 kB to 153. One
  reused number formatter in the browser took a refresh from 5.2 ms to 3.7.
- Sorting and filtering were measured before being designed, against a
  server-side twin of every client-side candidate. They belong in the
  browser; `docs/SPECS.md` section 10.1 has the nine-mode table.
- `docs/PERFORMANCE.md`, which records what was optimised, what was measured,
  and what was measured and rejected.

Reviewed externally by two other coding agents. What they found and what was
done about it is in the commit log; the short version is one real defect in
the new wire format's own guarantee, two pieces of debt that had been written
down and left, and three papercuts.

## 0.1.0, 30 August 2026

The collector and a working request grid. See
`docs/plans/2026-08-29-collector.md` for what that covers and what it
deliberately leaves to 0.2.

Settled before any of it was written:

- The main-screen renderer, chosen by measurement over four candidates. The
  hand-rolled virtualised grid refreshes in 4.8 ms against Tabulator's 46.8 at
  800 rows, freezes for none of the wall clock against 5 to 17 %, and never
  loses the selected row. The measurements are in `docs/SPECS.md` section 10.1.
- The wire protocol, which sends per-session invariants once rather than every
  tick after the bench measured 47 % of the payload as redundant.
- The observation budget, measured as server CPU from the tool's own session
  rather than as a round trip, so a distant server does not throttle a healthy
  one.

Added while building it: a demonstration database restored into the podman
container by `scripts/restoredb.sh`, and `sqlstress/`, a load generator that
runs `.sql` files against it for a set duration on a set number of threads.
The container had held only the system databases, which is enough to ask the
DMVs about a sleeping session and not enough for anything else: a query that
reads nothing produces no logical reads, no tempdb, no memory grant, and two
sessions cannot block each other without a row to lock.
