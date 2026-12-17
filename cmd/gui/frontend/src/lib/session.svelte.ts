import { Call, Events } from "@wailsio/runtime";
import type { Catalog, State } from "./types";

const methodPrefix = "main.ScribeService.";

export const session = $state<{
  catalog: Catalog | null;
  state: State | null;
  error: string | null;
  loading: boolean;
}>({
  catalog: null,
  state: null,
  error: null,
  loading: true,
});

let chain: Promise<unknown> = Promise.resolve();
let started = false;

function applyState(next: State) {
  if (!next) return;
  if (!session.state || (next.rev ?? 0) >= (session.state.rev ?? 0)) {
    session.state = next;
  }
}

export async function boot() {
  if (started) return;
  started = true;
  try {
    Events.On("scribe:state", (event: { data: State }) => {
      applyState(event.data);
    });
    const [catalog, state] = await Promise.all([
      Call.ByName(methodPrefix + "Bootstrap") as Promise<Catalog>,
      Call.ByName(methodPrefix + "GetState") as Promise<State>,
    ]);
    session.catalog = catalog;
    applyState(state);
  } catch (err) {
    session.error = errorText(err);
  } finally {
    session.loading = false;
  }
}

export function callState(method: string, ...args: unknown[]): Promise<State> {
  const run = chain.then(async () => {
    const next = (await Call.ByName(methodPrefix + "Command", method, args)) as State;
    applyState(next);
    return next;
  });
  chain = run.catch(() => undefined);
  return run.catch((err) => {
    session.error = errorText(err);
    throw err;
  });
}

export function fire(method: string, ...args: unknown[]) {
  void callState(method, ...args).catch(() => undefined);
}

export function quit() {
  void Call.ByName(methodPrefix + "Quit").catch(() => undefined);
}

export function setError(message: string | null) {
  session.error = message;
}

function errorText(err: unknown): string {
  if (err && typeof err === "object" && "message" in err) {
    return String((err as { message: unknown }).message);
  }
  return String(err);
}

export function clearLocalError() {
  session.error = null;
}
