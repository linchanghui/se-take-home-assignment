# Bot Preemption Design Roadmap

## 1. Background and Goal

This document defines an independent implementation roadmap for:

- Bot preemptive cancel while processing
- 2-second cooldown penalty after proactive cancel
- Fast/Normal bot cooperation to minimize VIP completion latency
- Frontend/API alignment for explicit bot type creation

Primary optimization target:

- Minimize VIP order completion time under concurrent fast/normal bots
- Avoid global thrashing (many bots canceling at once and entering cooldown)

Non-goals in this roadmap:

- Persistent storage
- Distributed scheduling across processes

---

## 2. Core Constraints

1. A bot can inspect global queue state while processing.
2. If proactive cancel happens:
   - Current normal order returns to original pending position.
   - Bot cannot acquire new orders for 2 seconds (cooldown).
3. `POST /api/v1/bots` must require `type` (`fast` or `normal`).
4. Decision logic must consider global throughput to avoid independent bots making harmful simultaneous cancels.

---

## 3. High-level Algorithm

Each bot runs a tick-based processing loop (for example every 100-200ms):

1. If cooldown is active, bot waits until cooldown expiry.
2. Acquire next order with bot-aware policy.
3. While processing:
   - Check if current order is normal and VIP is pending.
   - Apply preemption gate (global throttling and availability check).
   - If gate allows, proactive cancel and enter cooldown.
   - Otherwise continue cooking until complete.

Preemption gate in MVP:

- Allow cancel only when:
  - Current order tier is normal
  - `pendingVIP > 0`
  - Bot is not cooling
  - Global cancel throttle token is available in current window

---

## 4. Phased Delivery Plan

### Phase 0: Safety baseline and observability

Scope:

- Add internal runtime fields needed by scheduler state:
  - bot cooldown timestamp
  - optional last cancel timestamp / reason
- Add read-only queue stats helper APIs for decision making.

Unit tests:

- `QueueStats` returns consistent `pendingVIP` and `pendingNormal`.
- Cooldown state transitions are monotonic and thread-safe.

Exit criteria:

- No behavior change in existing order flow.
- Existing tests pass unchanged.

---

### Phase 1: Tick-based bot processing loop

Scope:

- Replace one-shot cook sleep with chunked tick processing loop.
- Preserve existing completion and interruption semantics.

Unit tests:

- Bot still completes order when no preemption condition exists.
- Tick loop honors context cancellation and remove-bot interruption path.
- No duplicate assignment under concurrent bots.

Exit criteria:

- Functional parity with old behavior in non-preemption scenarios.

---

### Phase 2: Proactive cancel + cooldown penalty

Scope:

- Implement proactive cancel trigger:
  - current processing order is normal
  - global pending VIP exists
- On proactive cancel:
  - call `CancelAndRequeue` to original tier/position rule
  - set cooldown to 2 seconds
  - block new acquire during cooldown

Unit tests:

- Normal order is requeued after proactive cancel.
- Bot cannot acquire new order during 2-second cooldown.
- After cooldown expiry, bot can acquire again.
- VIP wait introduced mid-processing can trigger preemption.

Exit criteria:

- All proactive cancel paths deterministic and race-safe.

---

### Phase 3: Global anti-thrashing gate

Scope:

- Add global cancel throttling (for example one proactive cancel per short window).
- Ensure independent bot sensing does not cause all bots to cancel simultaneously.

Unit tests:

- In multi-bot scenario with pending VIP burst, only gated number of bots cancel within a window.
- At least one worker remains productive (no full-cooldown blackout).
- VIP completion time is improved versus no-preemption baseline in test scenario.

Exit criteria:

- Significant reduction in cancel storms.
- Stable throughput under mixed VIP/normal load.

---

### Phase 4: API contract hardening

Scope:

- `POST /api/v1/bots` requires explicit `type`.
- Missing type and invalid type both return 400 with clear error.

Unit tests:

- Missing `type` -> 400
- Invalid `type` -> 400
- `type=fast` and `type=normal` -> success

Exit criteria:

- API behavior fully aligned with frontend requirements.

---

### Phase 5: Frontend adaptation

Scope:

- Update UI to create bot with explicit type only.
- Add separate actions (`+ Fast Bot`, `+ Normal Bot`) or equivalent selector.
- Surface backend validation errors in UI.

Unit tests:

- Frontend request payload includes `type`.
- Error state displayed when backend returns 400.
- Bot list rendering supports type/state display.

Exit criteria:

- No frontend path sends bot creation without type.

---

### Phase 6: End-to-end regression and performance checks

Scope:

- Validate full flow with mixed bots and mixed tiers.
- Add deterministic scenario tests for VIP latency objective.

Unit tests:

- End-to-end scenario: normal processing gets preempted, cooldown applies, VIP finishes earlier than non-preemptive baseline.
- Existing priority rules still hold:
  - VIP vs normal queue ordering
  - FIFO within each tier
  - remove latest bot semantics

Exit criteria:

- All legacy + new tests pass.
- No regressions in queue correctness.

---

## 5. Suggested File Touch Order

1. `internal/service/kitchen.go`
2. `internal/repository/memory/memory.go`
3. `internal/repository/memory/memory_test.go`
4. `internal/service/kitchen_test.go`
5. `internal/api/server.go`
6. `internal/api/server_test.go`
7. `web/src/App.tsx`
8. frontend test files (`web/src/*.test.tsx`)

---

## 6. Risks and Mitigations

- Risk: over-preemption reduces total throughput.
  - Mitigation: global cancel throttling window.
- Risk: race between complete/cancel.
  - Mitigation: keep repository conflict checks as single source of truth.
- Risk: cooldown handling drifts with real clock in tests.
  - Mitigation: use fake/recording clock and deterministic assertions.

---

## 7. Definition of Done

- Phases 0-6 completed in order.
- Each phase has dedicated unit tests merged with code.
- All repository tests pass.
- API and frontend behavior are consistent with explicit bot type requirement and preemptive scheduling intent.
