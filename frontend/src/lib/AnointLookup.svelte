<script lang="ts">
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { AnointResults } from '../../bindings/poe2filter/internal/app/models'
  import type { Priced } from '../../bindings/poe2filter/internal/anoint/models'
  import AnointEmotions from './AnointEmotions.svelte'
  import { money } from './format'
  import { t } from './i18n.svelte'

  // The market's Anoints tab: every notable an amulet can be anointed with,
  // found by name or effect, with what its three Liquid Emotions cost at the
  // filter's prices. The search runs in Go on each key press (a local call,
  // nothing goes online), so typing narrows the list at once.
  let query = $state('')
  let sort = $state<'' | 'cost' | '-cost'>('')
  let data = $state<AnointResults | null>(null)
  let input = $state<HTMLInputElement | null>(null)
  let seq = 0

  async function run() {
    const mine = ++seq
    try {
      const res = await AppService.SearchAnoints(query, sort)
      if (mine === seq) data = res
    } catch {
      if (mine === seq) data = null
    }
  }

  // A key press runs the search at once; the sequence number drops answers
  // that arrive after a newer one.
  $effect(() => {
    void query
    void sort
    run()
  })

  const results = $derived<Priced[]>(data?.results ?? [])
  const divineEx = $derived(data?.divineEx ?? 0)
  const pricedAt = $derived(data?.pricedAt ? new Date(data.pricedAt) : null)
  const hasPrices = $derived(!!data?.league)

  function total(n: Priced): string {
    if (!n.totalEx && !n.complete) return t('an.unpriced')
    return (n.complete ? '' : '≥ ') + money(n.totalEx, divineEx)
  }

  onMount(() => {
    input?.focus()
    // The anoint shortcut opens the market here; prices may have moved since
    // the tab was last open.
    const off = Events.On('market-mode', (event) => {
      if (event.data !== 'anoint') return
      run()
      requestAnimationFrame(() => { input?.focus(); input?.select() })
    })
    return () => off()
  })
</script>

<div class="anoint-root">
  <div class="bar">
    <input bind:this={input} bind:value={query} placeholder={t('an.search')} spellcheck="false" onkeydown={(event) => { if (event.key === 'Escape') query = '' }} />
    <div class="sort" role="group">
      <button class:on={sort === ''} onclick={() => (sort = '')}>{t('an.sort.relevance')}</button>
      <button class:on={sort === 'cost'} onclick={() => (sort = 'cost')}>{t('an.sort.cheap')}</button>
      <button class:on={sort === '-cost'} onclick={() => (sort = '-cost')}>{t('an.sort.dear')}</button>
    </div>
  </div>
  <p class="meta">
    {#if data}{t('an.count', data.total)}{#if data.total > results.length} · {t('an.showing', results.length)}{/if}{/if}
    {#if data && hasPrices && pricedAt} · {t('an.source', data.treeVersion, data.league, pricedAt.toLocaleString())}{/if}
  </p>
  {#if data && !hasPrices}<p class="notice">{t('an.noPrices')}</p>{/if}
  <div class="list">
    {#each results as n (n.id)}
      <article class="row">
        <div class="head">
          <strong>{n.name}</strong>
          <span class="total" class:partial={!n.complete} title={n.complete ? t('an.total') : t('an.partial', (n.missing ?? []).join(', '))}>{total(n)}</span>
        </div>
        <ul class="stats">
          {#each n.stats ?? [] as line}<li>{line}</li>{/each}
        </ul>
        <AnointEmotions emotions={n.emotions ?? []} {divineEx} />
      </article>
    {:else}
      {#if data}<p class="empty">{t('an.none')}</p>{/if}
    {/each}
  </div>
</div>

<style>
  .anoint-root { min-height: 0; flex: 1; display: flex; flex-direction: column; overflow: hidden; padding: 8px; }
  .bar { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 6px; }
  .bar input { min-width: 0; padding: 7px; border: 1px solid var(--ui-line-strong,#46463d); background: var(--ui-sunk,#111311); color: var(--ui-gold-bright,#d8cfb1); font-size: 10px; }
  .sort { display: flex; }
  .sort button { padding: 5px 8px; border: 1px solid var(--ui-line,#34362f); background: var(--ui-surface,#171917); color: var(--ui-muted,#898d85); font-size: 9.5px; }
  .sort button + button { border-left: 0; }
  .sort button.on { color: var(--gold-bright); border-color: var(--gold-dim); background: var(--ui-hover,#20221e); }
  .meta { margin: 6px 1px; color: var(--ui-muted,#777d76); font-size: 9px; }
  .notice { margin: 0 0 6px; padding: 7px; border: 1px solid var(--ui-line-strong,#6d5a36); background: var(--ui-surface,#1d1a12); color: var(--ui-warn,#d9c79a); font-size: 9.5px; }
  .list { min-height: 0; flex: 1; overflow: auto; }
  .row { margin-bottom: 6px; padding: 7px 8px; border: 1px solid var(--ui-line,#30322b); background: var(--ui-sunk,#11130f); }
  .head { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; }
  .head strong { color: var(--ui-gold-bright,#ddd4b5); font-family: var(--serif); font-size: 11px; }
  .total { flex: 0 0 auto; color: var(--gold-bright); font-size: 10.5px; font-weight: bold; white-space: nowrap; }
  .total.partial { color: var(--ui-warn,#d9924a); cursor: help; }
  .stats { margin: 4px 0 6px; padding: 0; list-style: none; color: var(--ui-text,#aeb9d5); font-size: 9.5px; line-height: 1.4; }
  .empty { padding: 10px 2px; color: var(--ui-muted,#777d76); font-size: 10px; }
</style>
