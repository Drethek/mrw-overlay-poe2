<script lang="ts">
  import type { Priced } from '../../bindings/poe2filter/internal/anoint/models'
  import AnointEmotions from './AnointEmotions.svelte'
  import { money } from './format'
  import { t } from './i18n.svelte'

  // Shown under a price-checked amulet with an "Allocates <Notable>" anoint:
  // what the notable does and what anointing it costs now.
  let { anoint, divineEx }: { anoint: Priced; divineEx: number } = $props()

  const total = $derived(!anoint.totalEx && !anoint.complete ? t('an.unpriced') : (anoint.complete ? '' : '≥ ') + money(anoint.totalEx, divineEx))
</script>

<section class="anoint-card">
  <div class="head">
    <span><small>{t('an.card')}</small> <strong>{anoint.name}</strong></span>
    <span class="total" class:partial={!anoint.complete} title={anoint.complete ? t('an.total') : t('an.partial', (anoint.missing ?? []).join(', '))}>{t('an.total')}: {total}</span>
  </div>
  <ul class="stats">
    {#each anoint.stats ?? [] as line}<li>{line}</li>{/each}
  </ul>
  <AnointEmotions emotions={anoint.emotions ?? []} {divineEx} />
</section>

<style>
  .anoint-card { margin: 6px 0; padding: 6px 8px; border: 1px solid var(--ui-line,#30322b); border-left: 3px solid var(--gold-dim,#8c7b50); background: var(--ui-sunk,#11130f); }
  .head { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; }
  .head small { color: var(--ui-muted,#777d76); font-size: 9px; text-transform: uppercase; }
  .head strong { color: var(--ui-gold-bright,#ddd4b5); font-family: var(--serif); font-size: 11px; }
  .total { flex: 0 0 auto; color: var(--gold-bright); font-size: 10px; font-weight: bold; white-space: nowrap; }
  .total.partial { color: var(--ui-warn,#d9924a); cursor: help; }
  .stats { margin: 3px 0 5px; padding: 0; list-style: none; color: var(--ui-text,#aeb9d5); font-size: 9.5px; line-height: 1.35; }
</style>
