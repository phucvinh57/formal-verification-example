// Live order updates. Grounds: infrastructure/events/hub.go, httpapi orderEvents, orderNotifier.
// Publish, Subscribe and Unsubscribe each hold the mutex from start to end, so a channel is never
// closed while it is being sent to. A full buffer loses its oldest event: browsers reload the order
// on every event, so the newest one is enough.
module events {
  type SubId = int
  type PubId = int
  type Phase = New | Open | Leaving | Closed   // Leaving: gone, but not unsubscribed yet
  type Sub = { phase: Phase, buffered: int, stalled: bool }  // stalled: the browser reads nothing

  const SUBS: Set[SubId]
  const HTTP: Set[PubId]      // request goroutines: net/http recovers their panics
  const WORKER: Set[PubId]    // expiry worker: a panic here ends the process
  const CAPACITY: int         // 8 in hub.go
  const DROP_OLDEST: bool     // a full buffer drops an event instead of waiting: true in hub.go

  var subs: SubId -> Sub
  var sending: PubId -> Set[SubId]   // subscribers still to be sent to; holds the mutex
  var crashed: bool
  var failedRequests: int            // requests that panicked after committing

  pure val PUBLISHERS: Set[PubId] = HTTP.union(WORKER)

  /// The channel stays open until Unsubscribe gets the mutex.
  def isOpen(s: SubId): bool = subs.get(s).phase == Open or subs.get(s).phase == Leaving
  val mutexFree: bool = PUBLISHERS.forall(p => sending.get(p) == Set())

  action init: bool = all {
    subs' = SUBS.mapBy(_ => { phase: New, buffered: 0, stalled: false }),
    sending' = PUBLISHERS.mapBy(_ => Set()),
    crashed' = false, failedRequests' = 0,
  }

  action setSub(s: SubId, v: Sub): bool = all {
    not(crashed),
    subs' = subs.set(s, v), sending' = sending, crashed' = crashed, failedRequests' = failedRequests,
  }

  action subscribe(s: SubId): bool = all { subs.get(s).phase == New, mutexFree, setSub(s, { ...subs.get(s), phase: Open }) }
  action unsubscribe(s: SubId): bool = all { subs.get(s).phase == Open, setSub(s, { ...subs.get(s), phase: Leaving }) }
  action closeChannel(s: SubId): bool = all {
    subs.get(s).phase == Leaving, mutexFree, setSub(s, { ...subs.get(s), phase: Closed }),
  }
  action stall(s: SubId): bool = all {
    subs.get(s).phase == Open, not(subs.get(s).stalled), setSub(s, { ...subs.get(s), stalled: true }),
  }
  action deliver(s: SubId): bool = all {
    subs.get(s).phase == Open, not(subs.get(s).stalled), subs.get(s).buffered > 0,
    setSub(s, { ...subs.get(s), buffered: subs.get(s).buffered - 1 }),
  }

  action publish(p: PubId): bool = all {
    not(crashed),
    mutexFree,
    SUBS.exists(isOpen),
    sending' = sending.set(p, SUBS.filter(isOpen)),
    subs' = subs, crashed' = crashed, failedRequests' = failedRequests,
  }

  def blocksOn(s: SubId): bool = not(DROP_OLDEST) and subs.get(s).buffered >= CAPACITY

  /// Sending on a closed channel panics.
  action send(p: PubId, s: SubId): bool = all {
    not(crashed),
    sending.get(p).contains(s),
    if (subs.get(s).phase == Closed) all {
      crashed' = WORKER.contains(p),
      failedRequests' = failedRequests + (if (HTTP.contains(p)) 1 else 0),
      sending' = sending.set(p, Set()),
      subs' = subs,
    } else all {
      not(blocksOn(s)),
      subs' = subs.setBy(s, x => { ...x, buffered: if (x.buffered < CAPACITY) x.buffered + 1 else CAPACITY }),
      sending' = sending.setBy(p, q => q.exclude(Set(s))),
      crashed' = crashed, failedRequests' = failedRequests,
    }
  }

  action step: bool = {
    nondet s = SUBS.oneOf()
    nondet p = PUBLISHERS.oneOf()
    any { subscribe(s), unsubscribe(s), closeChannel(s), stall(s), deliver(s), publish(p), send(p, s) }
  }

  invariant serverKeepsRunning: bool = not(crashed)
  invariant noRequestPanics: bool = failedRequests == 0
  /// One browser that stops reading must not hold up payments, cancellations or expiry.
  invariant publishersNeverStuck: bool = PUBLISHERS.forall(p => sending.get(p).forall(s =>
    not(isOpen(s) and (subs.get(s).stalled or subs.get(s).phase == Leaving) and blocksOn(s))))
  invariant bufferWithinCapacity: bool = SUBS.forall(s => subs.get(s).buffered <= CAPACITY)

  observation wBuffered = SUBS.exists(s => subs.get(s).buffered > 0)
  observation wClosed = SUBS.exists(s => subs.get(s).phase == Closed)
  observation wPublishing = PUBLISHERS.exists(p => sending.get(p) != Set())
}

module events_small { import events(SUBS = Set(1, 2), HTTP = Set(1), WORKER = Set(2), CAPACITY = 2, DROP_OLDEST = true).* }
