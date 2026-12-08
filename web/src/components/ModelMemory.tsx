"use client";

import { useCallback, useEffect, useState } from "react";
import { freeModelMemory, getModelMemory, type ModelMemory as Memory } from "@/lib/agents";
import styles from "./AgentSettings.module.css";

function gib(bytes: number): string {
  return `${(bytes / 1024 ** 3).toFixed(1)} GiB`;
}

/** Shows which models hold GPU memory on the model server and frees this backend's models. */
export function ModelMemory({ disabled }: { disabled: boolean }) {
  const [memory, setMemory] = useState<Memory | null>(null);
  const [loading, setLoading] = useState(false);
  const [freeing, setFreeing] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

  const refresh = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setMemory(await getModelMemory());
    } catch (e) {
      setError(e instanceof Error ? e.message : "GPU memory status unavailable.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  async function free() {
    setFreeing(true);
    setNotice("");
    setError("");
    try {
      const result = await freeModelMemory();
      if (result.memory) setMemory(result.memory);
      else void refresh();
      setNotice(result.freed.length ? `Freed: ${result.freed.join(", ")}.` : "None of this backend's models was in GPU memory.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "The model could not be freed.");
    } finally {
      setFreeing(false);
    }
  }

  const ours = memory?.models.filter(m => m.ours) ?? [];
  return (
    <section className={styles.roles} aria-labelledby="model-memory-title">
      <div className={styles.catalog}>
        <span id="model-memory-title">
          GPU memory
          {memory?.keep_alive ? ` · keep-alive ${memory.keep_alive}` : ""}
          {memory?.idle_unload ? ` · auto free ${memory.idle_unload} after a review` : ""}
        </span>
        <button type="button" className={styles.textBtn} disabled={loading} onClick={() => void refresh()}>
          {loading ? "Checking…" : "Refresh"}
        </button>
      </div>
      {memory && (
        <p className={styles.hint}>
          {memory.models.length === 0
            ? "No model is loaded on the model server."
            : memory.models
                .map(m => `${m.name}${m.ours ? " (this backend)" : ""}: ${gib(m.vram_bytes)} VRAM`)
                .join(" · ")}
        </p>
      )}
      <p className={styles.hint}>
        Freeing asks Ollama to unload the model (keep_alive 0). It stops no process and leaves other users&apos; models
        loaded. The next review loads the model again.
      </p>
      <button
        type="button"
        className={styles.secondaryBtn}
        disabled={disabled || freeing || ours.length === 0 || memory?.busy}
        onClick={() => void free()}
      >
        {freeing ? "Freeing…" : "Free GPU memory now"}
      </button>
      {notice && <p className={styles.okMsg} role="status">{notice}</p>}
      {error && <p className={styles.errMsg} role="alert">{error}</p>}
    </section>
  );
}
