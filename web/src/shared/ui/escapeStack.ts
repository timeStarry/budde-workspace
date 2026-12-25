interface EscapeEntry {
  id: string;
  priority: number; // Lower number = higher priority (L1 edit popup -> L6 drawer)
  dismiss: () => void;
}

/**
 * 6-layer deterministic Esc dismissal stack (DESIGN-02 §8.2):
 * L1 editor popup -> L2 dropdown -> L3 artifact fullscreen -> L4 <dialog> -> L5 diff/filter -> L6 drawer.
 */
class EscapeStackManager {
  private entries: EscapeEntry[] = [];

  push(id: string, priority: number, dismiss: () => void): () => void {
    this.entries = this.entries.filter((e) => e.id !== id);
    this.entries.push({ id, priority, dismiss });
    this.entries.sort((a, b) => a.priority - b.priority);
    return () => {
      this.entries = this.entries.filter((e) => e.id !== id);
    };
  }

  getTopId(): string | null {
    return this.entries[0]?.id ?? null;
  }

  isTop(id: string): boolean {
    return this.entries.length === 0 || this.entries[0]?.id === id;
  }

  dismissTop(): boolean {
    const top = this.entries[0];
    if (!top) return false;
    top.dismiss();
    return true;
  }
}

export const escapeStack = new EscapeStackManager();
