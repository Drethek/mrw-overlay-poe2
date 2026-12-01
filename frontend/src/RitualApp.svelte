<script lang="ts">
  // The Ritual altar list: every reward checked at the current altar with
  // the Ritual shortcut, best worth per 1,000 Tribute first. With the
  // Tribute the player has read off the altar's header, each reward is
  // marked to buy now or to defer. The list lives in memory on the Go side;
  // this window only shows it.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { RitualView } from '../bindings/poe2filter/internal/app/models'
  import type { Entry } from '../bindings/poe2filter/internal/ritual/models'
  import { t, locale } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { money } from './lib/format'

  let view = $state<RitualView | null>(null)

  function accept(next: RitualView) {
    if (view && next.seq < view.seq) return
    view = next
  }

  onMount(() => {
    AppService.GetRitualView().then(accept).catch(() => {})
    const off = Events.On('ritual-view', (event) => accept(event.data as RitualView))
    const offLang = followAppLanguage()
    return () => {
      off()
      offLang()
    }
  })

  const entries = $derived(view?.entries ?? [])
  const divine = $derived(view?.divineEx ?? 0)

  function tribute(n: number) {
    return n.toLocaleString(locale())
  }

  function title(e: Entry) {
    const name = e.display || e.name
    return e.count > 1 ? `${e.count}× ${name}` : name
  }

  async function toggleDeferred(e: Entry) {
    accept(await AppService.ToggleRitualDeferred(e.key))
  }

  async function toggleBought(e: Entry) {
    accept(await AppService.ToggleRitualBought(e.key))
  }

  async function reset() {
    accept(await AppService.ResetRitualSession())
  }
</script>

<main class="ritual-shell">
  <header>
    <strong>{t('ritual.title')}</strong>
    <span class="tribute">
      {view?.available ? t('ritual.available', tribute(view.available)) : t('ritual.availableUnknown')}
    </span>
    <button class="reset" title={t('ritual.resetHint')} disabled={!entries.length} onclick={reset}>{t('ritual.reset')}</button>
    <button class="close" title={t('window.close')} onclick={() => AppService.HideRitual()}>×</button>
  </header>

  {#if view?.advice === 'reroll'}
    <p class="advice">{t('ritual.reroll')}</p>
  {/if}
  {#if view?.message}
    <p class="notice">{t(view.message === 'error' ? 'ritual.error' : 'ritual.noItem')}</p>
  {/if}

  <div class="body">
    {#if !entries.length}
      <p class="empty">{t('ritual.empty', view?.hotkey || 'Alt+R')}</p>
    {:else}
      <ol>
        {#each entries as e (e.key)}
          <li class:last={e.key === view?.last} class:buy={e.plan === 'buy'} class:defer={e.plan === 'defer'} class:pass={e.plan === 'pass'} class:short={e.plan === 'short'} class:deferred={e.deferred || e.bought}>
            <div class="row">
              <span class="name rarity-{e.rarity}" title={e.base ? `${title(e)} · ${e.base}` : title(e)}>{title(e)}</span>
              {#if e.bought}
                <span class="tag done">{t('ritual.boughtTag')}</span>
              {:else if e.deferred}
                <span class="tag done">{t('ritual.deferredTag')}</span>
              {:else if e.plan === 'buy'}
                <span class="tag buy">{t('ritual.buy')}</span>
              {:else if e.plan === 'defer'}
                <span class="tag defer">{t('ritual.deferTag')}</span>
              {:else if e.plan === 'pass'}
                <span class="tag pass">{t('ritual.pass')}</span>
              {:else if e.plan === 'short'}
                <span class="tag short" title={t('ritual.shortHint')}>{t('ritual.short')}</span>
              {:else if !e.priced}
                <span class="tag check">{t('ritual.check')}</span>
              {/if}
              <button class="mark" class:on={e.bought} title={t(e.bought ? 'ritual.unbuyHint' : 'ritual.boughtHint')} onclick={() => toggleBought(e)}>
                {e.bought ? t('ritual.undo') : t('ritual.markBought')}
              </button>
              <button class="mark" class:on={e.deferred} title={t(e.deferred ? 'ritual.undeferHint' : 'ritual.deferredHint')} onclick={() => toggleDeferred(e)}>
                {e.deferred ? t('ritual.undo') : t('ritual.markDeferred')}
              </button>
            </div>
            <div class="row figures">
              {#if e.priced}
                <span class="value">{money(e.valueEx, divine)}</span>
              {:else}
                <span class="unpriced">{t('ritual.unpriced')}</span>
              {/if}
              <span class="cost" class:missing={!e.cost} class:short={!!view?.available && !!e.cost && !e.affordable}>
                {e.cost ? t('ritual.cost', tribute(e.cost)) : t('ritual.costUnknown')}
              </span>
              {#if e.deferCost}
                <span class="defer-cost">{t('ritual.deferCost', tribute(e.deferCost))}</span>
              {/if}
            </div>
            {#if e.perK > 0}
              <div class="ratio">{t('ritual.perK', money(e.perK, divine))}</div>
            {/if}
          </li>
        {/each}
      </ol>
    {/if}
  </div>
  <footer>{t('ritual.count', entries.length)}</footer>
</main>

<style>
  .ritual-shell { height:100vh; box-sizing:border-box; display:flex; flex-direction:column; border:1px solid var(--line-strong); background:linear-gradient(180deg,var(--ui-tint,rgba(255,255,255,.025)),transparent 180px),var(--grain),var(--ui-tint,rgba(12,14,16,.97)); }
  header { height:37px; flex:0 0 37px; display:flex; align-items:center; gap:8px; padding:0 8px; border-bottom:1px solid var(--ui-line-strong,#47483e); background:var(--ui-surface-3,#151817); --wails-draggable:drag; }
  header strong { color:var(--gold-bright); font-family:var(--serif); font-size:12px; text-transform:uppercase; white-space:nowrap; }
  header .tribute { flex:1; min-width:0; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; color:var(--muted); font-size:11px; }
  header button { --wails-draggable:no-drag; border:0; background:transparent; color:var(--ui-text-2,#a6a89e); }
  header button:hover:not(:disabled) { color:var(--gold-bright); background:var(--ui-surface-3,#252722); }
  header button:disabled { opacity:.45; }
  header .reset { padding:3px 8px; border:1px solid var(--ui-line-strong,#4b473b); font-size:11px; }
  header .close { width:26px; height:25px; font-size:18px; }
  .notice { margin:0; padding:6px 10px; border-bottom:1px solid var(--ui-line,#34342e); background:var(--ui-sunk,#111311); color:var(--ui-bad,#d54a45); font-size:12px; }
  .body { flex:1; min-height:0; overflow:auto; padding:6px 8px; }
  .empty { margin:24px 12px; text-align:center; color:var(--muted); }
  ol { list-style:none; margin:0; padding:0; display:flex; flex-direction:column; gap:5px; }
  li { padding:6px 8px; border:1px solid var(--ui-line,#34342e); border-left:3px solid var(--ui-line-strong,#4b473b); background:var(--ui-surface,#151713); }
  li.buy { border-left-color:var(--ui-ok,#5fae5a); }
  li.defer { border-left-color:var(--ui-warn,#c9a13b); }
  li.last { box-shadow:inset 0 0 0 1px var(--gold,#a88d55); }
  .row { display:flex; align-items:center; gap:8px; min-width:0; }
  .name { flex:1; min-width:0; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; color:var(--gold-bright); font-weight:600; }
  .rarity-unique { color:#d68d45; }
  .rarity-rare { color:#ebe27a; }
  .rarity-magic { color:#8f94ff; }
  .rarity-gem { color:#1ba29b; }
  .tag { padding:0 6px; border:1px solid currentColor; border-radius:2px; font-size:10px; font-weight:700; text-transform:uppercase; letter-spacing:.05em; }
  .tag.buy { color:var(--ui-ok,#5fae5a); }
  .tag.defer { color:var(--ui-warn,#c9a13b); }
  .tag.pass { color:var(--ui-bad,#d54a45); }
  .tag.check { color:var(--muted); }
  .tag.short { color:var(--ui-bad,#d54a45); }
  li.short { border-left-color:var(--ui-bad,#d54a45); }
  .tag.done { color:var(--muted); }
  li.deferred { opacity:.45; border-left-color:var(--ui-line,#34342e); }
  .mark { padding:0 6px; border:1px solid var(--ui-line-strong,#4b473b); border-radius:2px; background:transparent; color:var(--ui-text-2,#a6a89e); font-size:10px; white-space:nowrap; }
  .mark:hover { color:var(--gold-bright); }
  .mark.on { color:var(--gold-bright); border-color:var(--gold,#a88d55); }
  li.pass { border-left-color:var(--ui-bad,#d54a45); opacity:.7; }
  .advice { margin:0; padding:6px 10px; border-bottom:1px solid var(--ui-line,#34342e); background:var(--ui-sunk,#111311); color:var(--gold-bright); font-family:var(--serif); font-size:13px; text-align:center; }
  .figures { margin-top:3px; font-size:12px; color:var(--ui-text-2,#a6a89e); flex-wrap:wrap; column-gap:12px; }
  .value { color:var(--gold-bright); font-weight:600; }
  .unpriced { color:var(--ui-warn,#c9a13b); }
  .cost.missing { color:var(--muted); font-style:italic; }
  .cost.short { color:var(--ui-bad,#d54a45); }
  .defer-cost { color:var(--muted); }
  .ratio { margin-top:3px; color:var(--gold-bright); font-family:var(--serif); font-size:13px; }
  footer { flex:0 0 auto; padding:4px 10px; border-top:1px solid var(--ui-line,#34342e); color:var(--muted); font-size:11px; }
</style>
