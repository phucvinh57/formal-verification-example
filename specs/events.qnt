// Live order updates. Grounds: infrastructure/events/hub.go, httpapi orderEvents, orderNotifier.
// Publish copies the subscriber list under the mutex, then sends without it.
module events {
  type SubId = int
  type PubId = int
  type Phase = New | Open | Closed
  type Sub = { phase: Phase, buffered: int, stalled: bool }  // stalled: the browser reads nothing

  const SUBS: Set[SubId]
  const HTTP: Set[PubId]      // request goroutines: net/http recovers their panics
  const WORKER: Set[PubId]    // expiry worker: a panic here ends the process
  const CAPACITY: int         // 8 in hub.go

  var subs: SubId -> Sub
  var sending: PubId -> Set[SubId]   // copied subscribers still to be sent to
  var crashed: bool
  var failedRequests: int            // requests that panicked after committing

  pure val PUBLISHERS: Set[PubId] = HTTP.union(WORKER)

  action init: bool = all {
    subs' = SUBS.mapBy(_ => { phase: New, buffered: 0, stalled: false }),
    sending' = PUBLISHERS.mapBy(_ => Set()),
    crashed' = false, failedRequests' = 0,
  }

  action setSub(s: SubId, v: Sub): bool = all {
    not(crashed),
    subs' = subs.set(s, v), sending' = sending, crashed' = crashed, failedRequests' = failedRequests,
  }

  action subscribe(s: SubId): bool = all { subs.get(s).phase == New, setSub(s, { ...subs.get(s), phase: Open }) }
  action unsubscribe(s: SubId): bool = all { subs.get(s).phase == Open, setSub(s, { ...subs.get(s), phase: Closed }) }
  action stall(s: SubId): bool = all {
    subs.get(s).phase == Open, not(subs.get(s).stalled), setSub(s, { ...subs.get(s), stalled: true }),
  }
  action deliver(s: SubId): bool = all {
    subs.get(s).phase == Open, not(subs.get(s).stalled), subs.get(s).buffered > 0,
    setSub(s, { ...subs.get(s), buffered: subs.get(s).buffered - 1 }),
  }

  action publish(p: PubId): bool = all {
    not(crashed),
    sending.get(p) == Set(),
    SUBS.exists(s => subs.get(s).phase == Open),
    sending' = sending.set(p, SUBS.filter(s => subs.get(s).phase == Open)),
    subs' = subs, crashed' = crashed, failedRequests' = failedRequests,
  }

  /// `ch <- ev`: waits while the buffer is full, panics if the channel is closed.
  action send(p: PubId, s: SubId): bool = all {
    not(crashed),
    sending.get(p).contains(s),
    if (subs.get(s).phase == Closed) all {
      crashed' = WORKER.contains(p),
      failedRequests' = failedRequests + (if (HTTP.contains(p)) 1 else 0),
      sending' = sending.set(p, Set()),
      subs' = subs,
    } else all {
      subs.get(s).buffered < CAPACITY,
      subs' = subs.setBy(s, x => { ...x, buffered: x.buffered + 1 }),
      sending' = sending.setBy(p, q => q.exclude(Set(s))),
      crashed' = crashed, failedRequests' = failedRequests,
    }
  }

  action step: bool = {
    nondet s = SUBS.oneOf()
    nondet p = PUBLISHERS.oneOf()
    any { subscribe(s), unsubscribe(s), stall(s), deliver(s), publish(p), send(p, s) }
  }

  invariant serverKeepsRunning: bool = not(crashed)
  invariant noRequestPanics: bool = failedRequests == 0
  /// One browser that stops reading must not hold up payments, cancellations or expiry.
  invariant publishersNeverStuck: bool = PUBLISHERS.forall(p => sending.get(p).forall(s =>
    not(subs.get(s).phase == Open and subs.get(s).stalled and subs.get(s).buffered >= CAPACITY)))

  observation wBuffered = SUBS.exists(s => subs.get(s).buffered > 0)
  observation wClosed = SUBS.exists(s => subs.get(s).phase == Closed)
  observation wPublishing = PUBLISHERS.exists(p => sending.get(p) != Set())
}

module events_small { import events(SUBS = Set(1, 2), HTTP = Set(1), WORKER = Set(2), CAPACITY = 2).* }
