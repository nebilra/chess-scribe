<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { boot, fire, session, setError } from "./lib/session.svelte";
  import { applyTheme } from "./lib/theme";
  import type { State } from "./lib/types";

  import HelpModal from "./components/HelpModal.svelte";
  import NoticeModal from "./components/NoticeModal.svelte";
  import Home from "./screens/Home.svelte";
  import Setup from "./screens/Setup.svelte";
  import Game from "./screens/Game.svelte";
  import GameOver from "./screens/GameOver.svelte";
  import SprintIntro from "./screens/SprintIntro.svelte";
  import DailyIntro from "./screens/DailyIntro.svelte";
  import Run from "./screens/Run.svelte";
  import SprintResult from "./screens/SprintResult.svelte";
  import DailyResult from "./screens/DailyResult.svelte";
  import DrillSetup from "./screens/DrillSetup.svelte";
  import Drill from "./screens/Drill.svelte";
  import DrillSummary from "./screens/DrillSummary.svelte";
  import Progress from "./screens/Progress.svelte";
  import Theme from "./screens/Theme.svelte";

  let helpOpen = $state(false);

  function openHelp() {
    helpOpen = true;
  }

  function captureKey(event: KeyboardEvent) {
    if (helpOpen) {
      if (event.key === "Escape" || event.key === "Enter" || event.key === "q" || event.key === "Q" || event.key === "?") {
        event.preventDefault();
        helpOpen = false;
      }
      event.stopImmediatePropagation();
      return;
    }
    if (session.state?.notice) {
      if (event.key === "Enter" || event.key === "Escape") {
        event.preventDefault();
        void fire("DismissNotice");
      }
      event.stopImmediatePropagation();
    }
  }

  onMount(() => {
    window.addEventListener("keydown", captureKey, true);
    void boot();
  });

  onDestroy(() => {
    window.removeEventListener("keydown", captureKey, true);
  });

  $effect(() => {
    const catalog = session.catalog;
    if (!catalog) return;
    const active = catalog.themes.find((theme) => theme.id === session.state?.themeId) ?? catalog.themes[0];
    applyTheme(active, catalog.themeVars);
  });

  function chipLabel(view: State): string {
    switch (view.screen) {
      case "home":
        return "Local-first";
      case "setup":
        return "Game setup";
      case "game":
        return view.game ? `${view.game.modeLabel} · L${view.game.level}` : "Game";
      case "gameOver":
        return "Result";
      case "sprintIntro":
        return "Sprint";
      case "run":
        return view.run ? `${view.run.title} run` : "Run";
      case "sprintResult":
        return "Sprint result";
      case "dailyIntro":
        return "Daily sheet";
      case "dailyResult":
        return "Daily result";
      case "drillSetup":
        return "Drill setup";
      case "drill":
        return view.drill ? `Drill · ${view.drill.index + 1}/${view.drill.total}` : "Drill";
      case "drillSummary":
        return "Drill summary";
      case "progress":
        return "Progress";
      case "theme":
        return "Appearance";
      default:
        return "";
    }
  }

  const view = $derived(session.state);
  const catalog = $derived(session.catalog);
</script>

{#if session.loading && !view}
  <div class="loading-screen">
    <div style="text-align: center;">
      <div class="brand-mark" style="margin: 0 auto 14px; width: 48px; height: 48px; font-size: 30px;">♞</div>
      <div class="brand-name" style="font-size: 24px;">SCRIBE</div>
      <div class="muted" style="margin-top: 8px; font-size: 13px;">Opening your library…</div>
    </div>
  </div>
{:else if !view || !catalog}
  <div class="loading-screen">
    <div class="card card-pad" style="max-width: 480px;">
      <div class="overline">Could not start</div>
      <div class="modal-title" style="margin-top: 6px;">The app did not load.</div>
      <p class="muted" style="margin-top: 10px;">{session.error ?? "No state was returned by the core."}</p>
      <div class="modal-actions">
        <button class="btn btn-primary" type="button" onclick={() => location.reload()}>Reload</button>
      </div>
    </div>
  </div>
{:else}
  <div class="app-shell">
    <header class="topbar">
      <div class="brand">
        <div class="brand-mark" aria-hidden="true">♞</div>
        <div class="brand-text">
          <span class="brand-name">SCRIBE</span>
          <span class="brand-tagline">{catalog.tagline}</span>
        </div>
      </div>
      <div class="topbar-actions">
        <span class="topbar-chip">{chipLabel(view)}</span>
        <button class="icon-button" type="button" onclick={openHelp} aria-label="Open help">
          <span aria-hidden="true">?</span> Help
        </button>
      </div>
    </header>

    <main class="screen">
      {#if view.screen === "home" && view.home}
        <Home home={view.home} {catalog} onhelp={openHelp} />
      {:else if view.screen === "setup" && view.setup}
        <Setup setup={view.setup} />
      {:else if view.screen === "game" && view.game}
        <Game game={view.game} onhelp={openHelp} />
      {:else if view.screen === "gameOver" && view.gameOver}
        <GameOver over={view.gameOver} />
      {:else if view.screen === "sprintIntro" && view.sprintIntro}
        <SprintIntro intro={view.sprintIntro} {catalog} onhelp={openHelp} />
      {:else if view.screen === "dailyIntro" && view.dailyIntro}
        <DailyIntro intro={view.dailyIntro} onhelp={openHelp} />
      {:else if view.screen === "run" && view.run}
        <Run run={view.run} />
      {:else if view.screen === "sprintResult" && view.sprintResult}
        <SprintResult result={view.sprintResult} />
      {:else if view.screen === "dailyResult" && view.dailyResult}
        <DailyResult result={view.dailyResult} />
      {:else if view.screen === "drillSetup" && view.drillSetup}
        <DrillSetup setup={view.drillSetup} />
      {:else if view.screen === "drill" && view.drill}
        <Drill drill={view.drill} />
      {:else if view.screen === "drillSummary" && view.drillSummary}
        <DrillSummary summary={view.drillSummary} />
      {:else if view.screen === "progress" && view.progress}
        <Progress progress={view.progress} />
      {:else if view.screen === "theme"}
        <Theme state={view} {catalog} />
      {:else}
        <div class="screen-inner">
          <div class="card card-pad">
            <div class="empty-note">This screen is unavailable.</div>
            <button class="btn" type="button" onclick={() => fire("GoHome")}>Home</button>
          </div>
        </div>
      {/if}
    </main>
  </div>
{/if}

{#if helpOpen && view && catalog}
  <HelpModal onclose={() => (helpOpen = false)} />
{/if}

{#if view?.notice}
  <NoticeModal notice={view.notice} />
{/if}

{#if session.error}
  <div class="toast" role="status">
    <span>{session.error}</span>
    <button type="button" aria-label="Dismiss error" onclick={() => setError(null)}>×</button>
  </div>
{/if}
