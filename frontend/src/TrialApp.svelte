<script lang="ts">
  // Danger warnings laid over the game on Trial of the Sekhemas and Trial of
  // Chaos modifiers. Like the Expedition labels, the window covers the
  // game's client area and lets clicks through; boxes come in the game's
  // physical pixels.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { TrialView } from '../bindings/poe2filter/internal/app/models'
  import type { TrialMatch } from '../bindings/poe2filter/internal/overlay/models'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'

  let view = $state<TrialView | null>(null)
  let dpr = $state(window.devicePixelRatio || 1)
  let width = $state(window.innerWidth)
  // Reads up to this one were hidden and must not come back (see
  // ExpeditionApp: a hidden window keeps its last frame).
  let cleared = -1

  function accept(next: TrialView) {
    if (next.seq <= cleared || (view && next.seq < view.seq)) return
    view = next
    dpr = window.devicePixelRatio || 1
    width = window.innerWidth
  }

  function clear(seq: number) {
    cleared = Math.max(cleared, seq)
    if (view && view.seq <= cleared) view = null
  }

  onMount(() => {
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
      el.style.pointerEvents = 'none'
    }
    AppService.GetTrialView().then(accept).catch(() => {})
    const off = Events.On('trial-view', (event) => accept(event.data as TrialView))
    const offClear = Events.On('trial-clear', (event) => clear(Number(event.data)))
    const offLang = followAppLanguage()
    return () => {
      off()
      offClear()
      offLang()
    }
  })

  // A label near the right edge goes on the box's left instead.
  function onLeft(m: TrialMatch) {
    return (m.x + m.w) / dpr > width * 0.7
  }
</script>

{#if view}
  {#each view.matches ?? [] as m}
    <div
      class="box {m.tier}"
      style:left="{m.x / dpr - 4}px"
      style:top="{m.y / dpr - 3}px"
      style:width="{m.w / dpr + 8}px"
      style:height="{m.h / dpr + 6}px"
    ></div>
    <div
      class="label {m.tier}"
      class:left={onLeft(m)}
      style:left="{onLeft(m) ? m.x / dpr - 10 : (m.x + m.w) / dpr + 10}px"
      style:top="{(m.y + m.h / 2) / dpr}px"
      style:font-size="{Math.max(12, Math.min(18, (m.h / dpr) * 0.6))}px"
    >
      <b>{t(`trial.tier.${m.tier}`)}</b>
      <span class="name">{m.name}{m.numeral ? ` ${m.numeral}` : ''}</span>
      {#if m.effect}<span class="effect">{m.effect}</span>{/if}
    </div>
  {/each}
  {#if view.message}
    <div class="label message">{t(view.message === 'notFound' ? 'trial.notFound' : 'trial.error')}</div>
  {/if}
{/if}

<style>
  .box,
  .label {
    position: fixed;
    --tier: #f5c542;
  }
  .danger { --tier: #ff4d4f; }
  .caution { --tier: #f5c542; }
  .helpful { --tier: #3ddc84; }
  .box {
    border: 3px solid var(--tier);
    border-radius: 4px;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.85), 0 0 10px color-mix(in srgb, var(--tier) 60%, transparent);
  }
  .label {
    transform: translateY(-50%);
    display: flex;
    flex-direction: column;
    gap: 0.1em;
    max-width: 22em;
    padding: 0.3em 0.6em;
    border: 1px solid var(--tier);
    border-left-width: 5px;
    border-radius: 3px;
    background: rgba(8, 8, 8, 0.92);
    color: #f2f2f2;
    line-height: 1.3;
  }
  .label.left { transform: translate(-100%, -50%); }
  .label b {
    color: var(--tier);
    font-size: 0.8em;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .name { font-weight: 600; }
  .effect { color: #cfcfcf; font-size: 0.88em; }
  .message {
    left: 2vw;
    top: 12vh;
    transform: none;
    font-size: 15px;
    border-left-width: 1px;
    --tier: #555042;
  }
</style>
