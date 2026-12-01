<script lang="ts">
  import type { EmotionPrice } from '../../bindings/poe2filter/internal/anoint/models'
  import { money } from './format'
  import { t } from './i18n.svelte'

  // The three emotions of an anoint, in the bench's order (a repeated one is
  // listed twice, as it is paid twice), each with its price.
  let { emotions, divineEx }: { emotions: EmotionPrice[]; divineEx: number } = $props()
</script>

<ol class="emotions">
  {#each emotions as e, i (i)}
    <li class="tier-{e.tier}" class:unpriced={!e.found}>
      <span class="name">{e.item}</span>
      <b>{e.found ? money(e.valueEx, divineEx) : t('an.unpriced')}</b>
    </li>
  {/each}
</ol>

<style>
  .emotions { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 4px; margin: 0; padding: 0; list-style: none; }
  .emotions li { display: flex; flex-direction: column; gap: 1px; min-width: 0; padding: 4px 6px; border: 1px solid var(--ui-line,#34362f); border-left-width: 3px; background: var(--ui-surface,#171914); font-size: 9px; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--ui-gold-bright,#cfc6a8); }
  b { color: var(--gold-bright); font-weight: 600; }
  .unpriced b { color: var(--ui-muted,#777d76); font-weight: normal; }
  /* One colour per grade, cheapest to dearest. */
  .tier-diluted { border-left-color: #6f8f9a; }
  .tier-liquid { border-left-color: #8c74b5; }
  .tier-concentrated { border-left-color: #c29a4a; }
  .tier-potent { border-left-color: #c2554a; }
</style>
