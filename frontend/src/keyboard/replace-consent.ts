/** Consent to replace what the keyboard stores and nobody can back up. */
export interface ReplaceBinding {
  CanReplaceStored(): Promise<unknown>;
  AllowReplace(): Promise<unknown>;
}

function binding(): Partial<ReplaceBinding> | undefined {
  return (window as { go?: { main?: { Keyboard?: Partial<ReplaceBinding> } } })
    .go?.main?.Keyboard;
}

/** Whether the consent was already given: it outlives a reload of the page. */
export async function replaceAllowed(): Promise<boolean> {
  return (
    (await binding()
      ?.CanReplaceStored?.()
      .catch(() => false)) === true
  );
}

export async function allowReplace(): Promise<boolean> {
  return (
    (await binding()
      ?.AllowReplace?.()
      .catch(() => false)) === true
  );
}
