import { t } from "../i18n.svelte";

const RECOVERY_PENDING = "lighting-recovery-pending";

const codeOf = (error: unknown): unknown =>
  error instanceof Error ? error.message : error;

export const isRecoveryPending = (error: unknown): boolean =>
  codeOf(error) === RECOVERY_PENDING;

/** Message affiché pour les erreurs stables du pont d'application matérielle. */
export function applyFailure(error: unknown): string {
  switch (codeOf(error)) {
    case "lighting-access-denied":
      return t(
        "The system denied access to the wired keyboard. On Linux, check the permissions on its hidraw node; on macOS, allow KEYZ in Input Monitoring. No write performed.",
      );
    case "lighting-no-wired-keyboard":
      return t(
        "No wired KEYZ detected. Connect via USB; the receiver is read-only. No write performed.",
      );
    case RECOVERY_PENDING:
      return t(
        "A recovery backup exists or is inaccessible. An earlier lighting change is still pending. If the keyboard looks right, keep the current lighting; otherwise follow the recovery procedure.",
      );
    case "lighting-drawing-not-saved":
      return t("The drawing could not be saved locally. No write performed.");
    default:
      return t(
        "Apply not confirmed. If a backup exists, keep it and consult the recovery procedure.",
      );
  }
}
