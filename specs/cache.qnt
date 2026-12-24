// Product cache. Grounds: infrastructure/cache/products.go, CatalogService.Product and Update.
// Every method holds the same exclusive lock. Get also hands out the product's version, which
// Invalidate raises; Put stores nothing if the version has moved on since.
module cache {
  type ReaderId = int
  type Reader =
    | Idle
    | Waiting                                   // wants the lock
    | Looking                                   // holds the lock
    | Deleting                                  // holds the lock, about to delete() the expired entry
    | Missed(int)                               // lock released, will read the database; cache version seen
    | Loaded({ data: int, seen: int })          // database version read, not cached yet
  type Entry = { present: bool, version: int, expired: bool }

  const READERS: Set[ReaderId]
  const MAX_VERSION: int

  var readers: ReaderId -> Reader
  var entry: Entry
  var dbVersion: int
  var cacheVersion: int     // raised by every Invalidate
  var invalidating: bool    // a writer has committed but not invalidated yet

  pure val EMPTY: Entry = { present: false, version: 0, expired: false }

  def at(pc: Reader): Set[ReaderId] = READERS.filter(r => readers.get(r) == pc)
  val mapLocked: bool = at(Looking).union(at(Deleting)) != Set()

  action init: bool = all {
    readers' = READERS.mapBy(_ => Idle), entry' = EMPTY, dbVersion' = 0,
    cacheVersion' = 0, invalidating' = false,
  }

  action goto(r: ReaderId, pc: Reader): bool = readers' = readers.set(r, pc)
  action keepDb: bool = all {
    dbVersion' = dbVersion, invalidating' = invalidating, cacheVersion' = cacheVersion,
  }

  action lookBegin(r: ReaderId): bool = all {
    readers.get(r) == Idle, goto(r, Waiting), entry' = entry, keepDb,
  }
  action lock(r: ReaderId): bool = all {
    readers.get(r) == Waiting, not(mapLocked), goto(r, Looking), entry' = entry, keepDb,
  }
  action lookEnd(r: ReaderId): bool = all {
    readers.get(r) == Looking,
    goto(r, if (not(entry.present)) Missed(cacheVersion) else if (entry.expired) Deleting else Idle),
    entry' = entry, keepDb,
  }
  action deleteExpired(r: ReaderId): bool = all {
    readers.get(r) == Deleting, goto(r, Missed(cacheVersion)), entry' = EMPTY, keepDb,
  }
  action loadFromDb(r: ReaderId): bool = match readers.get(r) {
    | Missed(v) => all { goto(r, Loaded({ data: dbVersion, seen: v })), entry' = entry, keepDb }
    | _ => all { false, goto(r, Idle), entry' = entry, keepDb }
  }
  action storeEntry(r: ReaderId): bool = match readers.get(r) {
    | Loaded(l) => all {
        not(mapLocked),
        goto(r, Idle),
        entry' = if (l.seen == cacheVersion) { present: true, version: l.data, expired: false } else entry,
        keepDb,
      }
    | _ => all { false, goto(r, Idle), entry' = entry, keepDb }
  }
  action ttlPasses: bool = all {
    entry.present, entry' = { ...entry, expired: true }, readers' = readers, keepDb,
  }
  /// Any committed change to the product: edit, restock, sale...
  action commitChange: bool = all {
    not(invalidating), dbVersion < MAX_VERSION,
    dbVersion' = dbVersion + 1, invalidating' = true, readers' = readers, entry' = entry,
    cacheVersion' = cacheVersion,
  }
  action invalidate: bool = all {
    invalidating, not(mapLocked), cacheVersion' = cacheVersion + 1,
    invalidating' = false, entry' = EMPTY, readers' = readers, dbVersion' = dbVersion,
  }

  action step: bool = {
    nondet r = READERS.oneOf()
    any { lookBegin(r), lock(r), lookEnd(r), deleteExpired(r), loadFromDb(r), storeEntry(r),
          ttlPasses, commitChange, invalidate }
  }

  /// Go aborts the whole process on concurrent map access with a write.
  invariant noConcurrentMapWrite: bool = at(Deleting).forall(d =>
    at(Deleting).union(at(Looking)) == Set(d))

  /// A live entry is current once the change that touched it has invalidated.
  invariant liveEntryIsCurrent: bool =
    (entry.present and not(entry.expired) and not(invalidating)) implies entry.version == dbVersion

  observation wDeletesExpired = at(Deleting) != Set()
  observation wCached = entry.present
  observation wInvalidated = dbVersion > 0 and not(invalidating)
}

module cache_small { import cache(READERS = Set(1, 2), MAX_VERSION = 2).* }
