// Fixed rules and server defaults the About page mentions. No API returns
// them, so each names its Go source: change both together.

/** internal/config/config.go, defaults(): attribution.min_hold. */
export const addressHoldMin = 15;
/** internal/config/config.go, defaults(): attribution.backfill_window. */
export const backfillMin = 15;
/** internal/config/config.go, defaults(): attribution.shared_retention. */
export const sharedRetentionDays = 14;
/** internal/config/config.go, defaults(): attribution.shared_min_sightings. */
export const sharedMinSightings = 2;
/** internal/attribution/causes.go, MaxCauses. */
export const maxCauses = 4;
/** internal/presence/presence.go, Window. */
export const silentMin = 10;
/** internal/collector/collector.go, rawRetention. */
export const rawDays = 30;
/** internal/game/game.go, RoundSize. */
export const roundQuestions = 10;
/** internal/service/games.go, RoundLifetime. */
export const roundLimitMin = 15;
/** internal/enforce/plan.go, MaxAddressesPerGroup. */
export const maxBlockedAddresses = 256;
/** internal/enforce/runner.go, RefreshFor: a block lives this many polls. */
export const blockLifetimePolls = 3;
/** internal/router/apply.go, MaxTTL: and never longer than this. */
const maxBlockLifetimeSec = 900;

/** How long a block stays on the router after the last refresh (enforce.RefreshFor). */
export function blockLifetimeSec(pollSec: number): number {
  return Math.min(blockLifetimePolls * pollSec, maxBlockLifetimeSec);
}
