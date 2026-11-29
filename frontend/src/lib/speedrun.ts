// The campaign speedrun's figures as the box and the tracker show them.
// Times are seconds; the clock shown is the one without loading screens.
import type { SpeedrunActView, SpeedrunRunView } from '../../bindings/poe2filter/internal/app/models'
import type { Best } from '../../bindings/poe2filter/internal/speedrun/models'

/** h:mm:ss, or m:ss under an hour. */
export function runClock(secs: number): string {
  const s = Math.max(0, Math.floor(secs))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const ss = String(s % 60).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

/** A difference to the best run: "−1:32", "+0:45" (whole seconds). */
export function runDelta(secs: number): string {
  const s = Math.round(secs)
  if (s === 0) return '±0:00'
  return (s < 0 ? '−' : '+') + runClock(Math.abs(s))
}

/** The run's clocks as they stand at now: while live they run on from at. */
export function liveClocks(run: SpeedrunRunView, at: number, now: number) {
  const dt = run.live ? Math.max(0, (now - at) / 1000) : 0
  return { loadless: run.loadless + dt, real: run.real + dt }
}

/** An act's segment: its split less the split before it in the same run. */
export function segments(acts: SpeedrunActView[]): number[] {
  let prev = 0
  return acts.map((a) => {
    if (!(a.split > 0)) return 0
    const seg = a.split - prev
    prev = a.split
    return seg
  })
}

/** How an act's split compares: ahead or behind the best run, or the best
 * segment ever (gold). */
export function splitMark(act: SpeedrunActView, seg: number, best: Best | null | undefined): 'gold' | 'ahead' | 'behind' | '' {
  if (!(act.split > 0) || !best) return ''
  const gold = best.gold?.[act.act]
  if (gold !== undefined && seg > 0 && seg < gold) return 'gold'
  const pb = best.splits?.[act.act]
  if (pb === undefined) return ''
  return act.split <= pb ? 'ahead' : 'behind'
}

/** The run's acts' total time (loading screens included). */
export function actTotal(a: SpeedrunActView): number {
  return a.world + a.town + a.trial + a.hideout
}

export const KINDS = ['world', 'town', 'trial', 'hideout'] as const
export type Kind = (typeof KINDS)[number]
