# Inbox clock foundation

This package measures elapsed or scheduled working time and calculates UTC
deadlines. It is an internal foundation for the proposed human-inbox response
targets; adding it alone changes no application behavior, database or UI.

`BusinessClock` accepts an IANA timezone and non-overlapping weekly shifts.
`BusinessClockWithExceptions` also accepts exact-date replacements: an empty
replacement closes the date, while explicit intervals can open a normally
closed date. Exceptions do not recur. Overnight schedules are authored as
separate intervals on their respective days.

```go
clock, err := BusinessClock("Africa/Johannesburg", []Shift{
    {Day: time.Monday, StartMinute: 8 * 60, EndMinute: 17 * 60},
    {Day: time.Tuesday, StartMinute: 8 * 60, EndMinute: 17 * 60},
})
if err != nil {
    // Return configuration validation to the administrator.
    return err
}
deadline := clock.Deadline(start, 2*time.Hour)
workingTime := clock.Elapsed(start, now, chronologicalNonOverlappingPauses)
nextOpening := clock.NextWorkingTime(now)
```

Intervals are half-open. Repeated local minutes during a daylight-saving
transition contribute twice; skipped minutes contribute no elapsed working
time. A pause with a zero end is still in progress. Callers supply chronological,
non-overlapping pauses derived from authorized case transitions.

The follow-up integration must retain immutable policy versions per case,
pause only the intended resolution clock, persist completed reply cycles,
scope reports before pagination and preserve the existing transfer SLA path.
Those application changes are deliberately outside this utility-only diff.

Run `go test -race ./internal/inboxsla`. Tests cover elapsed and business time,
waiting pauses, date exceptions, next openings, invalid calendars and daylight
saving transitions. No database, network or provider credential is required.
