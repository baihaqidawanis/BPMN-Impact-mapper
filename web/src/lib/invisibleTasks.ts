import type { InvisibleTask } from "./types";

export interface DetectedInvisibleTask extends InvisibleTask {
  /** Set when the τ is drawn as an unnamed or "τ" task (rule R4). */
  task_id?: string;
}

/** Runs the backend invisible prime task rule book on a before/after pair. */
export async function detectInvisibleTasks(beforeXml: string, afterXml: string, signal?: AbortSignal): Promise<DetectedInvisibleTask[]> {
  const response = await fetch("/backend/api/v1/invisible-tasks", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ before_xml: beforeXml, after_xml: afterXml }),
    cache: "no-store",
    signal,
  });
  if (!response.ok) throw new Error(`Invisible task check failed (${response.status}).`);
  const payload = (await response.json()) as { tasks?: DetectedInvisibleTask[] };
  return payload.tasks ?? [];
}

type Point = { x: number; y: number };

/** Midpoint of a connection's polyline, relative to its waypoint bounding box. */
export function connectionBadgeOffset(waypoints: Point[]): { top: number; left: number } {
  if (waypoints.length === 0) return { top: 0, left: 0 };
  const minX = Math.min(...waypoints.map(point => point.x));
  const minY = Math.min(...waypoints.map(point => point.y));
  const lengths = waypoints.slice(1).map((point, index) => Math.hypot(point.x - waypoints[index].x, point.y - waypoints[index].y));
  let remaining = lengths.reduce((sum, value) => sum + value, 0) / 2;
  for (let index = 0; index < lengths.length; index++) {
    if (remaining <= lengths[index] && lengths[index] > 0) {
      const ratio = remaining / lengths[index];
      const from = waypoints[index];
      const to = waypoints[index + 1];
      return { left: from.x + (to.x - from.x) * ratio - minX, top: from.y + (to.y - from.y) * ratio - minY };
    }
    remaining -= lengths[index];
  }
  return { left: waypoints[0].x - minX, top: waypoints[0].y - minY };
}
