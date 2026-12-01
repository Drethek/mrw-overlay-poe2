<script lang="ts">
  // The trial warnings' tiers, one row per modifier: Danger, Caution,
  // Helpful or Ignore. Only the rows the player changed are kept in
  // `tiers` (by modifier id); the rest follow the shipped defaults.
  import { onMount } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { TrialModifier } from '../../bindings/poe2filter/internal/overlay/models'
  import Segmented from './Segmented.svelte'
  import { t } from './i18n.svelte'

  let {
    tiers = $bindable(),
    onchange,
  }: {
    tiers: { [id: string]: string | undefined } | null | undefined
    onchange?: () => void
  } = $props()

  let mods = $state<TrialModifier[]>([])
  let trial = $state<'sekhemas' | 'chaos'>('sekhemas')
  let query = $state('')

  onMount(() => {
    AppService.TrialModifiers()
      .then((list) => (mods = list ?? []))
      .catch(() => {})
  })

  const order = ['danger', 'caution', 'helpful', 'ignore']
  const tierOptions = $derived(order.map((v) => ({ value: v, label: t(`trial.tier.${v}`) })))

  const shown = $derived(
    mods.filter((m) => {
      if (m.trial !== trial) return false
      const q = query.trim().toLowerCase()
      return !q || m.name.toLowerCase().includes(q) || m.effect.toLowerCase().includes(q)
    }),
  )

  function tierOf(m: TrialModifier) {
    return tiers?.[m.id] || m.default
  }

  function set(m: TrialModifier, tier: string) {
    const next = { ...(tiers ?? {}) }
    if (tier === m.default) delete next[m.id]
    else next[m.id] = tier
    tiers = Object.keys(next).length ? next : null
    onchange?.()
  }

  function reset() {
    const next = { ...(tiers ?? {}) }
    for (const m of mods) if (m.trial === trial) delete next[m.id]
    tiers = Object.keys(next).length ? next : null
    onchange?.()
  }
</script>

<div class="bar">
  <Segmented
    small
    bind:value={trial}
    options={[
      { value: 'sekhemas', label: t('trial.sekhemas') },
      { value: 'chaos', label: t('trial.chaos') },
    ]}
  />
  <input type="search" placeholder={t('trial.search')} bind:value={query} />
  <button type="button" onclick={reset}>{t('trial.reset')}</button>
</div>
<ul class="mods">
  {#each shown as m (m.id)}
    <li class:changed={tiers?.[m.id] && tiers[m.id] !== m.default}>
      <div class="text">
        <span class="name">{m.name}</span>
        <span class="kind">{t(`trial.kind.${m.kind}`)}{m.rank ? ` · ${m.rank}` : ''}</span>
        {#if m.effect}<span class="effect">{m.effect}</span>{/if}
      </div>
      <Segmented small value={tierOf(m)} options={tierOptions} onchange={(v) => set(m, v)} />
    </li>
  {/each}
</ul>

<style>
  .bar {
    display: flex;
    gap: 8px;
    align-items: center;
    margin: 8px 0;
  }
  .bar input {
    flex: 1;
    min-width: 0;
  }
  .mods {
    list-style: none;
    margin: 0;
    padding: 0;
    max-height: 420px;
    overflow-y: auto;
  }
  li {
    display: grid;
    grid-template-columns: 1fr minmax(220px, 260px);
    gap: 10px;
    align-items: center;
    padding: 6px 2px;
    border-bottom: 1px solid var(--line);
  }
  li.changed .name { color: var(--gold-bright, var(--ui-gold-bright)); }
  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .name { font-weight: 600; }
  .kind,
  .effect {
    color: var(--muted);
    font-size: 0.85em;
  }
</style>
