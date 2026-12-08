"use client";

import * as Tabs from "@radix-ui/react-tabs";
import type { ReactNode } from "react";
import styles from "./ProgressReport.module.css";

export function ResultTabs({ panels }: { panels: { id: string; label: string; content: ReactNode }[] }) {
  return (
    <Tabs.Root defaultValue={panels[0].id} className={styles.tabs}>
      <Tabs.List className={styles.tabList} aria-label="Result views">
        {panels.map(p => (
          <Tabs.Trigger key={p.id} value={p.id} className={styles.tab}>{p.label}</Tabs.Trigger>
        ))}
      </Tabs.List>
      {panels.map(p => (
        <Tabs.Content key={p.id} value={p.id} className={styles.panel}>{p.content}</Tabs.Content>
      ))}
    </Tabs.Root>
  );
}
